import { useState } from "react";
import { Button, Text, TextArea } from "@radix-ui/themes";
import { buildAdminMessage } from "../../lib/adminMessage";
import { AttentionItem } from "../../lib/attention";

async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Plain HTTP hosts commonly lack clipboard access, so try the browser's older copy path.
  }
  const textarea = document.createElement("textarea");
  textarea.value = text;
  textarea.setAttribute("readonly", "");
  textarea.style.position = "fixed";
  textarea.style.left = "-9999px";
  document.body.appendChild(textarea);
  textarea.select();
  const copied = document.execCommand("copy");
  document.body.removeChild(textarea);
  return copied;
}

export function CopyMessageButton({
  items,
  checkedAt,
  pageUrl,
  all = false,
}: {
  items: AttentionItem[] | AttentionItem;
  checkedAt: Date | string | number | null;
  pageUrl: string;
  all?: boolean;
}) {
  const [status, setStatus] = useState("");
  const [failedMessage, setFailedMessage] = useState("");
  const message = buildAdminMessage(items, { checkedAt, pageUrl });
  const copy = async () => {
    const copied = await copyText(message);
    setStatus(copied ? "Copied" : "Could not copy. Select the text instead.");
    setFailedMessage(copied ? "" : message);
  };
  return (
    <>
      <Button
        variant={all ? "soft" : "ghost"}
        size={all ? "2" : "1"}
        onClick={copy}
        aria-label={all ? "Copy a message about everything" : "Copy a message"}
        style={{ minHeight: 44, width: "fit-content" }}
      >
        {all ? "Copy a message about everything" : "Copy message"}
      </Button>
      <Text size="1" color="gray" aria-live="polite">{status}</Text>
      {failedMessage && (
        <TextArea
          aria-label="Message to copy"
          readOnly
          value={failedMessage}
          rows={Math.min(12, failedMessage.split("\n").length + 1)}
          style={{ width: "100%", marginTop: 8 }}
        />
      )}
    </>
  );
}
