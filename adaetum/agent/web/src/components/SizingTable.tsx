import { ReactNode } from "react";

// SizingTable is the plain detail table the Advanced sections share: a header row
// from `columns` (each name is unique within a table) over the caller's body rows.
export function SizingTable({ columns, children }: { columns: string[]; children: ReactNode }) {
  return (
    <table className="sizing-table">
      <thead><tr>{columns.map((name) => <th key={name}>{name}</th>)}</tr></thead>
      <tbody>{children}</tbody>
    </table>
  );
}
