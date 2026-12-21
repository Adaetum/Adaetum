import { Button, Flex, Text } from "@radix-ui/themes";
import { useState } from "react";
import { AddressCheck, checkAddress } from "../../lib/addressCheckApi";
import { errorText } from "../../lib/errorText";

export function AddressCheckPanel({ hosts }: { hosts: string[] }) {
  const [results, setResults] = useState<Record<string, AddressCheck>>({});
  const [loading, setLoading] = useState("");
  const [failure, setFailure] = useState("");
  async function run(host: string) {
    setLoading(host); setFailure("");
    try {
      const result = await checkAddress(host);
      setResults((old) => ({ ...old, [host]: result }));
    }
    catch (error) {
      const message = errorText(error).message;
      setFailure((error as { status?: number })?.status === 429 ? "Please wait a moment before checking another address." : message);
    }
    finally { setLoading(""); }
  }
  return <Flex direction="column" gap="2">
    {hosts.map((host) => {
      const result = results[host];
      return <div key={host}>
        <Flex gap="2" align="center" wrap="wrap">
          <Text size="2">{host}</Text>
          <Button size="1" variant="soft" disabled={Boolean(loading)} onClick={() => void run(host)}>{loading === host ? "Checking…" : "Check address"}</Button>
        </Flex>
        {result && <Flex direction="column" gap="1" mt="2" role="status">
          <Text size="1" color="gray">Seen from the cluster. DNS: {result.dns.error ? "could not be looked up" : result.dns.addresses?.join(", ") || "no addresses found"}.</Text>
          <Text size="1" color="gray">Reachable: {result.reachable.ok ? `yes (HTTP ${result.reachable.status})` : "no"}.</Text>
          <Text size="1" color="gray">
            Certificate: {!result.certificate.notAfter ? "could not be read" : result.certificate.matchesHost ? "matches this address" : "does not match this address"}
            {result.certificate.privateOrSelfSigned ? "; private or self-signed" : result.certificate.trusted ? "; chains to a system root" : ""}
            {result.certificate.daysLeft !== undefined ? result.certificate.daysLeft < 0 ? `; expired ${Math.abs(result.certificate.daysLeft)} days ago` : `; expires in ${result.certificate.daysLeft} days` : ""}
            {result.certificate.names?.length ? `; names ${result.certificate.names.join(", ")}` : ""}
            {result.certificate.issuer ? `; issued by ${result.certificate.issuer}` : ""}
            {result.certificate.notAfter ? `; date ${new Date(result.certificate.notAfter).toLocaleDateString()}` : ""}.
          </Text>
          <Text size="1" color="gray">Checked {new Date(result.checkedAt).toLocaleString()}.</Text>
        </Flex>}
        {failure && loading === "" && <Text size="1" color="red">{failure}</Text>}
      </div>;
    })}
  </Flex>;
}
