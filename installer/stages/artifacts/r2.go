package artifacts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Adaetum/Adaetum/installer/envfile"
	"github.com/Adaetum/Adaetum/installer/sys"
)

// r2 uploads to the cluster's Cloudflare R2 bucket through rclone. Credentials
// reach rclone as environment variables for the one command, never as arguments.
type r2 struct {
	run                           sys.Runner
	dir                           string
	endpoint, bucket, key, secret string
}

// backupSetup always writes a new, extensionless recovery object. The bootstrap
// Worker's artifact route cannot serve extensionless objects; recovery is through
// the operator's Cloudflare account, not the installer shared token.
func (r r2) backupSetup(ctx context.Context, local, key string) error {
	want, err := os.ReadFile(local)
	if err != nil {
		return fmt.Errorf("read setup recovery data: %w", err)
	}
	res, err := r.run.RunEnv(ctx, r.dir, r.env(), "", "rclone", "copyto", local, r.remote(key))
	if err != nil || !res.OK() {
		return fmt.Errorf("upload setup recovery data failed")
	}
	res, err = r.run.RunEnv(ctx, r.dir, r.env(), "", "rclone", "cat", r.remote(key))
	if err != nil || !res.OK() || !bytes.Equal(want, []byte(res.Stdout)) {
		return fmt.Errorf("setup recovery upload could not be verified")
	}
	return nil
}

func (r r2) env() []string {
	return []string{
		"RCLONE_CONFIG_CLUSTER_R2_TYPE=s3", "RCLONE_CONFIG_CLUSTER_R2_PROVIDER=Cloudflare",
		"RCLONE_CONFIG_CLUSTER_R2_ACCESS_KEY_ID=" + r.key, "RCLONE_CONFIG_CLUSTER_R2_SECRET_ACCESS_KEY=" + r.secret,
		"RCLONE_CONFIG_CLUSTER_R2_ENDPOINT=" + r.endpoint, "RCLONE_CONFIG_CLUSTER_R2_NO_CHECK_BUCKET=true",
	}
}

func (r r2) remote(key string) string { return "cluster_r2:" + r.bucket + "/" + key }

// remoteSize returns the size of an object, or false when it is not there.
func (r r2) remoteSize(ctx context.Context, key string) (int64, bool) {
	res, err := r.run.RunEnv(ctx, r.dir, r.env(), "", "rclone", "lsjson", r.remote(key), "--files-only")
	if err != nil || !res.OK() {
		return 0, false
	}
	var items []struct {
		Size *int64 `json:"Size"`
	}
	if json.Unmarshal([]byte(res.Stdout), &items) != nil || len(items) == 0 || items[0].Size == nil {
		return 0, false
	}
	return *items[0].Size, true
}

// cat reads a small object, such as a build marker.
func (r r2) cat(ctx context.Context, key string) (string, error) {
	res, err := r.run.RunEnv(ctx, r.dir, r.env(), "", "rclone", "cat", r.remote(key))
	if err != nil {
		return "", err
	}
	if !res.OK() {
		return "", fmt.Errorf("%s is not in R2", key)
	}
	return res.Stdout, nil
}

// DownloadISO copies a verified installer from the operator's bucket to dest. It
// goes through a partial file and is renamed only after the size and SHA-256 that
// the build run recorded both match, so an interrupted or wrong download never
// appears under the real name. Credentials come from the rendered .env in root.
func DownloadISO(ctx context.Context, run sys.Runner, root, key string, size int64, sum, dest string) error {
	v := envfile.Read(filepath.Join(root, ".env"))
	for _, k := range []string{"R2_ENDPOINT", "R2_BUCKET", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"} {
		if v[k] == "" {
			return fmt.Errorf("missing %s in .env", k)
		}
	}
	bucket := r2{run: run, dir: root, endpoint: v["R2_ENDPOINT"], bucket: v["R2_BUCKET"], key: v["R2_ACCESS_KEY_ID"], secret: v["R2_SECRET_ACCESS_KEY"]}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	partial := dest + ".partial"
	res, err := run.RunEnv(ctx, root, bucket.env(), "", "rclone", "copyto", bucket.remote(key), partial)
	if err != nil || !res.OK() {
		os.Remove(partial)
		return fmt.Errorf("download of %s failed", key)
	}
	f, err := os.Open(partial)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	f.Close()
	if err != nil || n != size || (sum != "" && hex.EncodeToString(h.Sum(nil)) != sum) {
		os.Remove(partial)
		return fmt.Errorf("downloaded %s does not match the build that published it", filepath.Base(key))
	}
	return os.Rename(partial, dest)
}
