import { Callout } from "@radix-ui/themes";
import { CircleAlert } from "lucide-react";

export function Problem({ children }: { children: string }) {
  return (
    <Callout.Root color="red" highContrast role="alert">
      <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
      <Callout.Text>{children}</Callout.Text>
    </Callout.Root>
  );
}
