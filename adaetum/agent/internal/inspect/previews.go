package inspect

import (
	"regexp"
	"strconv"
)

// PreviewProject is the Argo CD project every preview runs in (pods/argocd/previews/project.yaml).
const PreviewProject = "adaetum-preview"

// Preview is one running pull-request preview, taken from its Argo CD application. The
// cluster names the application and its namespace preview-<pull request number>-<app>
// (pods/argocd/previews/applicationset.yaml.tmpl).
type Preview struct {
	// Name is the application's name, which is also its namespace and its tailnet host name.
	Name   string `json:"name"`
	App    string `json:"app"`
	Number int    `json:"number"`
	// Address opens the running preview. It is empty when the app names no front door (no
	// Tailscale ingress was created) or the tailnet name is not known.
	Address string `json:"address,omitempty"`
}

var previewName = regexp.MustCompile(`^preview-([0-9]+)-(.+)$`)

// derivePreviews lists the previews among the Argo CD applications. The address is only
// given when the preview's namespace really has a Tailscale ingress, so the link is never a
// guess: the host name is the application's name, which the route chart uses as its host.
func derivePreviews(apps []ArgoApp, ingresses []Ingress, tailnetDomain string) []Preview {
	var previews []Preview
	for _, app := range apps {
		match := previewName.FindStringSubmatch(app.Name)
		if app.Project != PreviewProject || match == nil {
			continue
		}
		number, _ := strconv.Atoi(match[1])
		preview := Preview{Name: app.Name, App: match[2], Number: number}
		if tailnetDomain != "" {
			for _, ingress := range ingresses {
				if ingress.Namespace == app.DestNamespace && ingress.Class == "tailscale" {
					scheme := "https://"
					if ingress.HTTPOnly {
						scheme = "http://"
					}
					preview.Address = scheme + app.Name + "." + tailnetDomain
					break
				}
			}
		}
		previews = append(previews, preview)
	}
	return previews
}
