// Presentation copy only. Stage order and execution remain owned by the Go engine.
export const chapterNumerals = ["I", "II", "III", "IV", "V", "VI", "VII", "VIII"];

export const journey: Record<string, { title: string; purpose: string; outcome: string }> = {
  repository: { title: "Secure your recovery base", purpose: "Create a private GitHub home for your cluster so you can rebuild it later.", outcome: "A private recovery repository connected to this checkout, with Adaetum preserved as upstream." },
  providers: { title: "Gather service access", purpose: "Connect Cloudflare for your domain and file storage, and Tailscale for your private network. Adaetum needs a Cloudflare token scoped to the chosen account/domain for DNS, tunnel, Workers and storage setup, plus a one-day Tailscale API token to find your network, set its cluster tag policy and create two app credentials.", outcome: "Your Cloudflare zone and private Tailscale network selected, with limited-use access prepared for setup." },
  profile: { title: "Choose your realm", purpose: "Set the domain and private network your cluster will use, then review the public settings before they are published. The settings file is named platform.yaml.", outcome: "Your platform.yaml (the public cluster settings file) and derived configuration published to your private repository." },
  media: { title: "Choose your install image", purpose: "Select and verify the Rocky Linux image for your first server.", outcome: "A local ISO verified against Rocky’s published checksum." },
  validate: { title: "Check your loadout", purpose: "Validate your profile and confirm provider access before building the installer.", outcome: "Read-only checks completed, or a clear explanation of what needs attention." },
  render: { title: "Prepare cluster configuration", purpose: "Turn your reviewed settings into runtime values and GitOps files—the version-controlled instructions Argo CD uses to configure the cluster.", outcome: "Runtime configuration generated and tracked configuration committed." },
  artifacts: { title: "Build and publish your kit", purpose: "Package your installer, publish recovery assets to Cloudflare R2 (its file storage), and start the repository workflows.", outcome: "Artifacts sent to Cloudflare storage, secrets synchronized to GitHub and workflows triggered." },
  finalize: { title: "Launch your first server", purpose: "Save the verified installer ISO and review the install, reboot and first-boot checkpoints.", outcome: "A verified installer ISO plus a guide to the first boot and failure logs." },
};
