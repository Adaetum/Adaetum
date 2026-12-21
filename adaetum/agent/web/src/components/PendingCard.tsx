import { Callout, Card, Text } from "@radix-ui/themes";
import { CircleAlert } from "lucide-react";

// PendingCard is what a live panel shows before its first data arrives: the error if
// loading failed, otherwise the waiting text.
export function PendingCard({ error, waiting }: { error: string | null | undefined; waiting: string }) {
  return (
    <Card size="2">
      {error ? (
        <Callout.Root color="red" role="alert">
          <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
          <Callout.Text>{error}</Callout.Text>
        </Callout.Root>
      ) : (
        <Text size="2" color="gray">{waiting}</Text>
      )}
    </Card>
  );
}
