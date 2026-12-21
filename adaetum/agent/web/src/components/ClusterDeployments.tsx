import { Badge, Callout, Code, Flex, Link, Text } from "@radix-ui/themes";
import { ColumnDef } from "@tanstack/react-table";
import { ExternalLink, Info } from "lucide-react";
import { useMemo, useState } from "react";
import { ArgoApp, Preview, Report } from "../api";
import { DataTable } from "./DataTable";
import { Toggle } from "./Filters";
import { StatusBadge } from "./StatusBadge";
import { argoConverged } from "../lib/status";
import { healthState, syncState } from "../lib/vocabulary";

// A preview deployment says so and links to the running preview when it has an address.
const columns = (previews: Map<string, Preview>): ColumnDef<ArgoApp, any>[] => [
  {
    id: "name",
    header: "Deployment",
    accessorFn: (row) => row.name,
    cell: ({ row }) => {
      const preview = previews.get(row.original.name);
      return (
        <Flex direction="column" gap="1">
          <Flex gap="2" align="center" wrap="wrap">
            <Text size="2" weight="medium">{row.original.name}</Text>
            {preview && <Badge variant="outline" color="violet">Preview of change #{preview.number}</Badge>}
            {preview?.address && (
              <Link href={preview.address} target="_blank" rel="noreferrer noopener" size="2">
                Open preview <ExternalLink size={12} aria-hidden style={{ verticalAlign: "-1px" }} />
              </Link>
            )}
          </Flex>
          {row.original.message && <Text size="1" color="red">{row.original.message}</Text>}
        </Flex>
      );
    },
  },
  {
    id: "sync",
    header: "Matches repository",
    // Worst first when sorted descending.
    accessorFn: (row) => syncState(row.sync).rank,
    cell: ({ row }) => {
      const state = syncState(row.original.sync);
      return <StatusBadge tone={state.tone} title={row.original.sync}>{state.label}</StatusBadge>;
    },
  },
  {
    id: "health",
    header: "Health",
    accessorFn: (row) => healthState(row.health).rank,
    cell: ({ row }) => {
      const state = healthState(row.original.health);
      return <StatusBadge tone={state.tone} title={row.original.health}>{state.label}</StatusBadge>;
    },
  },
  {
    id: "version",
    header: "Version",
    accessorFn: (row) => row.revision ?? "",
    cell: ({ row }) => (row.original.revision ? <Code size="1" variant="ghost">{row.original.revision}</Code> : <Text color="gray">—</Text>),
  },
];

// Every deployment (Argo CD application) in the cluster, including the ones that belong to no
// app, such as the platform's own. An app's own deployments are on its Deployments tab.
export function ClusterDeployments({ report, initialAttention = false }: { report: Report; initialAttention?: boolean }) {
  const [onlyAttention, setOnlyAttention] = useState(initialAttention);
  const deployments = report.rke2.argoApps ?? [];
  const previews = useMemo(() => new Map((report.rke2.previews ?? []).map((preview) => [preview.name, preview])), [report.rke2.previews]);
  const columnList = useMemo(() => columns(previews), [previews]);
  const visible = deployments.filter((item) => !onlyAttention || !argoConverged(item));

  return deployments.length === 0 ? (
    <Callout.Root color="gray">
      <Callout.Icon><Info size={16} /></Callout.Icon>
      <Callout.Text>No deployments were reported. Deployment tracking may not be set up on this cluster yet.</Callout.Text>
    </Callout.Root>
  ) : (
    <DataTable
      data={visible}
      columns={columnList}
      getRowId={(row) => `${row.namespace}/${row.name}`}
      noun="deployments"
      toolbar={<Toggle label="Needs attention only" checked={onlyAttention} onChange={setOnlyAttention} />}
      empty="Every deployment is up to date and healthy."
      initialSorting={[{ id: "sync", desc: true }]}
    />
  );
}
