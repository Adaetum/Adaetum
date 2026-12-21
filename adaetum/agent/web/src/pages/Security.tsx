import { Button, Callout, Flex, Skeleton, Text } from "@radix-ui/themes";
import { CircleAlert } from "lucide-react";
import { useNow } from "../app/useReport";
import { PageHeader } from "../components/PageHeader";
import { useToken } from "../lib/auth";
import { useLevers } from "../lib/securityApi";
import { errorText } from "../lib/errorText";
import { Login } from "./Login";
import { SecurityLevers } from "./security/SecurityLevers";

// Security lists the powerful things the agent can do to servers. They are off
// unless turned on. Flipping one applies to every server at once, takes effect at
// once, and is recorded. The agent decides whether a switch can be turned on at all:
// a missing token or program, or a record that cannot be written, keeps it off no
// matter what is clicked here.
export function Security() {
  const { levers, error, refresh } = useLevers();
  const now = new Date(useNow(15_000));
  const token = useToken();
  const formattedError = error ? errorText(error) : null;

  return (
    <>
      <PageHeader title="Security" description="Powerful actions this agent can take on your servers. They are off unless you turn them on." />
      {error === "This agent needs an access token." ? (
        <Login rejected={token !== ""} onSignedIn={refresh} />
      ) : levers ? (
        <SecurityLevers levers={levers} now={now} onChanged={refresh} />
      ) : error ? (
        <Callout.Root color="red" role="alert">
          <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
          <Callout.Text>
            Couldn't read the security settings: {formattedError?.message}
            <Button size="1" variant="soft" ml="2" onClick={refresh}>Retry</Button>
            {formattedError?.technicalDetail && <details><summary>Technical detail</summary><Text as="p" size="1">{formattedError.technicalDetail}</Text></details>}
          </Callout.Text>
        </Callout.Root>
      ) : (
        <Flex direction="column" gap="4" aria-busy="true" aria-label="Loading">
          <Skeleton height="72px" />
          <Skeleton height="160px" />
        </Flex>
      )}
    </>
  );
}
