import { Button, Callout, Card, Checkbox, Flex, Heading, RadioGroup, Skeleton, Text } from "@radix-ui/themes";
import { CircleAlert } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";
import { Login } from "../../pages/Login";

// Pieces the AI model and embedding pages share: same markup, parameterised by props.

export function ErrorCallout({ children }: { children: ReactNode }) {
  return (
    <Callout.Root color="red" role="alert">
      <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
      <Callout.Text>{children}</Callout.Text>
    </Callout.Root>
  );
}

// SettingsGate shows sign-in, the first load error or a skeleton until the page has its
// state, then renders the page body.
export function SettingsGate({ needsSignIn, rejected, onSignedIn, ready, error, children }: {
  needsSignIn: boolean;
  rejected: boolean;
  onSignedIn: () => void;
  ready: boolean;
  error: string | null;
  children: ReactNode;
}) {
  if (needsSignIn) return <Login rejected={rejected} onSignedIn={onSignedIn} />;
  if (ready) return <>{children}</>;
  return error ? <ErrorCallout>{error}</ErrorCallout> : <Skeleton height="200px" />;
}

// InUseCard is the "In use right now" summary at the top of both pages.
export function InUseCard({ heading, children }: { heading: ReactNode; children: ReactNode }) {
  return (
    <Card size="2">
      <Flex direction="column" gap="1">
        <Text size="2" color="gray">In use right now</Text>
        <Heading size="4" as="h2">{heading}</Heading>
        {children}
      </Flex>
    </Card>
  );
}

// ChooseSection is the "Choose" heading plus the radio group of options.
export function ChooseSection({ value, onValueChange, ariaLabel, options, footer }: {
  value: string;
  onValueChange: (value: string) => void;
  ariaLabel: string;
  options: ReactNode;
  footer: ReactNode;
}) {
  return (
    <Flex direction="column" gap="3" asChild>
      <section>
        <Heading size="4" as="h2">Choose</Heading>
        <RadioGroup.Root value={value} onValueChange={onValueChange} aria-label={ariaLabel}>
          <Flex direction="column" gap="3">{options}</Flex>
        </RadioGroup.Root>
        {footer}
      </section>
    </Flex>
  );
}

// OptionCard is one radio choice: its title and hint, with the fields for it (if it is
// the chosen one) as children.
export function OptionCard({ value, label, title, hint, disabled, style, children }: {
  value: string;
  label: string;
  title: ReactNode;
  hint: string;
  disabled?: boolean;
  style?: CSSProperties;
  children?: ReactNode;
}) {
  return (
    <Card size="2" style={style}>
      <Text as="label" size="2">
        <Flex gap="3" align="start">
          <RadioGroup.Item value={value} disabled={disabled} aria-label={label} />
          <Flex direction="column" gap="1" style={{ flex: 1 }}>
            <Text weight="medium">{title}</Text>
            <Text size="2" color="gray">{hint}</Text>
            {children}
          </Flex>
        </Flex>
      </Text>
    </Card>
  );
}

// ExternalConfirm is the "I understand this leaves the machine" checkbox.
export function ExternalConfirm({ checked, onChange, label, children }: {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
  children: ReactNode;
}) {
  return (
    <Text as="label" size="2">
      <Flex gap="2" align="start">
        <Checkbox checked={checked} onCheckedChange={(next) => onChange(next === true)} aria-label={label} />
        <span>{children}</span>
      </Flex>
    </Text>
  );
}

// TestFailure is the red result of a failed "Test it".
export function TestFailure({ error }: { error?: string }) {
  return <ErrorCallout>It didn't work: {error}</ErrorCallout>;
}

// TestUseButtons are "Test it" and "Use this"; a page's extra buttons go after them.
export function TestUseButtons({ busy, blocked, onTest, onUse, children }: {
  busy: string | null;
  blocked: boolean;
  onTest: () => void;
  onUse: () => void;
  children?: ReactNode;
}) {
  return (
    <Flex gap="2">
      <Button variant="soft" disabled={busy !== null} onClick={onTest}>
        {busy === "test" ? "Testing…" : "Test it"}
      </Button>
      <Button disabled={busy !== null || blocked} onClick={onUse}>
        {busy === "save" ? "Saving…" : "Use this"}
      </Button>
      {children}
    </Flex>
  );
}
