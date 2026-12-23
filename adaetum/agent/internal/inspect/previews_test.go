package inspect

import "testing"

func TestPreviewsAreFoundAndOnlyLinkedWhenTheyHaveATailnetIngress(t *testing.T) {
	apps := []ArgoApp{
		{Name: "preview-7-plex", Project: PreviewProject, DestNamespace: "preview-7-plex"},
		{Name: "preview-8-grafana", Project: PreviewProject, DestNamespace: "preview-8-grafana"},
		// Not previews: wrong project, or a production app that merely has a similar name.
		{Name: "preview-9-x", Project: "default", DestNamespace: "preview-9-x"},
		{Name: "plex", Project: "default"},
	}
	ingresses := []Ingress{
		{Namespace: "preview-7-plex", Class: "tailscale"},
		{Namespace: "preview-8-grafana", Class: "nginx"},
	}
	got := derivePreviews(apps, ingresses, "example.ts.net")
	if len(got) != 2 || got[0].Number != 7 || got[0].App != "plex" || got[0].Address != "https://preview-7-plex.example.ts.net" {
		t.Fatalf("got %+v", got)
	}
	if got[1].Address != "" {
		t.Errorf("a preview with no tailnet ingress was given an address: %+v", got[1])
	}
	if derivePreviews(apps, ingresses, "")[0].Address != "" {
		t.Error("an address was made without a tailnet name")
	}
}

func TestAPreviewOnATailnetWithoutHTTPSIsLinkedOverHTTP(t *testing.T) {
	read := func(ports string) string {
		ingresses, err := parseIngresses([]byte(`{"items":[{"metadata":{"namespace":"preview-7-plex","name":"preview-tailnet"},
			"spec":{"ingressClassName":"tailscale"},"status":{"loadBalancer":{"ingress":[{"hostname":"x","ports":[` + ports + `]}]}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		apps := []ArgoApp{{Name: "preview-7-plex", Project: PreviewProject, DestNamespace: "preview-7-plex"}}
		return derivePreviews(apps, ingresses, "example.ts.net")[0].Address
	}
	if got := read(`{"port":80}`); got != "http://preview-7-plex.example.ts.net" {
		t.Errorf("with HTTPS off: %s", got)
	}
	if got := read(`{"port":443},{"port":80}`); got != "https://preview-7-plex.example.ts.net" {
		t.Errorf("with HTTPS on: %s", got)
	}
}
