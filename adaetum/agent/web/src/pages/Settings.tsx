import { Callout, Card, Flex, SegmentedControl, Switch, Tabs, Text } from "@radix-ui/themes";
import { Info } from "lucide-react";
import { AppLocation, hrefFor } from "../app/routes";
import { PageHeader } from "../components/PageHeader";
import { SettingsSection } from "../components/settingsSection";
import { AssistantMode, clearViewModeSaveFailed, setAssistantMode, setShowAbout, setViewMode, useAssistantMode, useShowAbout, useViewMode, useViewModeSaveFailed } from "../lib/preferences";
import { AiModel } from "./AiModel";
import { Embedding } from "./Embedding";
import { Memory } from "./Memory";
import { Notifications } from "./Notifications";
import { People } from "./People";
import { Profile } from "./Profile";
import { Security } from "./Security";
import { Tailnet } from "./Tailnet";

const TABS = [
  { id: "general", label: "General" },
  { id: "profile", label: "Profile" },
  { id: "people", label: "People" },
  { id: "ai-model", label: "AI model" },
  { id: "memory", label: "Memory" },
  { id: "embedding", label: "Embedding" },
  { id: "notifications", label: "Notifications" },
  { id: "tailnet", label: "Tailnet" },
  { id: "security", label: "Security" },
] as const;
type TabId = (typeof TABS)[number]["id"];

// Every setting in one place. General holds this browser's preferences, Profile is about you and People about who can sign in; the rest are the
// pages that used to sit in the sidebar by themselves, unchanged and shown as sections.
export function Settings({ location }: { location: AppLocation }) {
  const requested = location.params.get("tab");
  const tab: TabId = TABS.find((item) => item.id === requested)?.id ?? "general";
  return (
    <>
      <PageHeader title="Settings" description="How the dashboard behaves, and how the assistant, its memory and the agent's powers are set up." />
      <Tabs.Root value={tab} onValueChange={(next) => { window.location.hash = hrefFor({ path: "settings", params: { tab: next } }); }}>
        <Tabs.List mb="4">
          {TABS.map((item) => <Tabs.Trigger key={item.id} value={item.id}>{item.label}</Tabs.Trigger>)}
        </Tabs.List>
        {/* Only the open section is mounted, so a section's own loading starts when it is opened. */}
        <SettingsSection.Provider value>
          {tab === "general" && <General />}
          {tab === "profile" && <Profile />}
          {tab === "people" && <People />}
          {tab === "ai-model" && <AiModel />}
          {tab === "memory" && <Memory />}
          {tab === "embedding" && <Embedding />}
          {tab === "notifications" && <Notifications />}
          {tab === "tailnet" && <Tailnet />}
          {tab === "security" && <Security />}
        </SettingsSection.Provider>
      </Tabs.Root>
    </>
  );
}

function General() {
  const viewMode = useViewMode();
  const mode = useAssistantMode();
  const showAbout = useShowAbout();
  const viewSaveFailed = useViewModeSaveFailed("settings");
  return (
    <Flex direction="column" gap="4" style={{ maxWidth: 640 }}>
      <Card size="3">
        <Flex justify="between" align="start" gap="4">
          <Flex direction="column" gap="1">
            <Text size="3" weight="medium" id="view-mode-label">View</Text>
            <Text size="2" color="gray">Basic keeps the menu simple. Advanced shows every page and section.</Text>
          </Flex>
          <SegmentedControl.Root value={viewMode} onValueChange={(next) => setViewMode(next as "basic" | "advanced", "settings")} aria-labelledby="view-mode-label">
            <SegmentedControl.Item value="basic">Basic</SegmentedControl.Item>
            <SegmentedControl.Item value="advanced">Advanced</SegmentedControl.Item>
          </SegmentedControl.Root>
        </Flex>
      </Card>
      {viewSaveFailed && <Text size="2" color="gray" role="status" aria-live="polite">Could not save this to your account. It is kept in this browser. <button type="button" onClick={clearViewModeSaveFailed}>Dismiss</button></Text>}
      <Card size="3">
        <Flex justify="between" align="start" gap="4">
          <Flex direction="column" gap="1">
            <Text size="3" weight="medium" as="label" htmlFor="show-about">Show “About this app” cards</Text>
            <Text size="2" color="gray">
              Adds a short description to each app’s Overview: what it is for, where its data lives and what to watch. The text
              is written into your cluster repository, by you or by an AI assistant, and reviewed there like any other change.
              Turning this off only hides the card in this browser.
            </Text>
          </Flex>
          <Switch id="show-about" checked={showAbout} onCheckedChange={setShowAbout} aria-label="Show About this app cards" />
        </Flex>
      </Card>
      <Card size="3">
        <Flex justify="between" align="start" gap="4" wrap="wrap">
          <Flex direction="column" gap="1" style={{ maxWidth: 380 }}>
            <Text size="3" weight="medium" id="assistant-mode-label">Assistant panel</Text>
            <Text size="2" color="gray">
              “Make room” keeps the page beside the assistant, so you can keep clicking around while it works. “Over the page”
              lays it on top, for when you want to focus on the conversation. On a narrow screen it always goes over the page.
            </Text>
          </Flex>
          <SegmentedControl.Root value={mode} onValueChange={(next) => setAssistantMode(next as AssistantMode)} aria-labelledby="assistant-mode-label">
            <SegmentedControl.Item value="split">Make room</SegmentedControl.Item>
            <SegmentedControl.Item value="over">Over the page</SegmentedControl.Item>
          </SegmentedControl.Root>
        </Flex>
      </Card>
      <Callout.Root color="gray" size="1">
        <Callout.Icon><Info size={14} /></Callout.Icon>
        <Callout.Text>Your view choice follows your account when available; other display settings stay in this browser. These settings change how the dashboard looks, not what the agent does.</Callout.Text>
      </Callout.Root>
    </Flex>
  );
}
