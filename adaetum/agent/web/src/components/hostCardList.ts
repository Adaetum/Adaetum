import { Node } from "../api";
import { ServerStatus } from "../lib/clusterApi";
import { HostScore, scoreHost } from "../lib/hostScore";

export interface HostCard {
  server: ServerStatus;
  node?: Node;
  score: HostScore | null;
}

// Joins each server in the cluster with what Kubernetes already says about it, so a server
// Kubernetes has not reported on still gets a card that says so. Nothing is measured on the
// machine for this: the cluster's own view is the source.
export function hostCards(servers: ServerStatus[], nodes: Node[]): HostCard[] {
  const byName = new Map(nodes.map((node) => [node.name, node]));
  return servers.map((server) => {
    const node = byName.get(server.server);
    return { server, node, score: scoreHost(node, nodes, server.status === "outdated") };
  });
}
