import { Button, Callout, Code, Flex, Text, TextField } from "@radix-ui/themes";
import { Check } from "lucide-react";
import { useEffect, useState } from "react";
import {
  ChooseSection,
  ErrorCallout,
  ExternalConfirm,
  InUseCard,
  OptionCard,
  SettingsGate,
  TestFailure,
  TestUseButtons,
} from "../components/ai/SettingsPageParts";
import { PageHeader } from "../components/PageHeader";
import { useToken } from "../lib/auth";
import {
  AssistantSettings,
  AssistantSettingsState,
  AssistantTest,
  fetchAssistantSettings,
  forgetAssistantKey,
  saveAssistantSettings,
  testAssistantSettings,
} from "../lib/assistantSettingsApi";
import { useSettingsPage } from "../lib/useSettingsPage";

type Busy = "test" | "save" | "off" | "key";

// What each kind of key source adds to the key hint.
const KEY_SOURCE_NOTES: Record<string, string> = {
  entered: "A key you saved earlier is in use. ",
  startup: "A key given when the agent started is in use. ",
};

type Preset = AssistantSettingsState["presets"][number];

// The form's values and what changes them. Typing in a field or choosing another service
// clears the last test, since it no longer describes what would be saved.
function useAiModelForm() {
  const page = useSettingsPage<AssistantSettingsState, Busy>(fetchAssistantSettings);
  const { load } = page;
  const token = useToken();
  const [provider, setProvider] = useState("anthropic");
  const [url, setUrl] = useState("");
  const [model, setModel] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [test, setTest] = useState<AssistantTest | null>(null);

  // Start the form at what is saved, once.
  useEffect(() => {
    void load().then((loaded) => {
      if (!loaded) return;
      setProvider(loaded.settings.provider || "anthropic");
      setUrl(loaded.settings.url || "");
      setModel(loaded.settings.model || "");
    });
  }, [load, token]);

  const edit = (setter: (value: string) => void) => (value: string) => {
    setter(value);
    setTest(null);
  };
  const choose = (id: string) => {
    setProvider(id);
    setTest(null);
    setConfirm(false);
    setApiKey("");
  };
  const candidate = (enabled: boolean): AssistantSettings => ({
    enabled,
    provider,
    url: provider === "openai" ? url.trim() : undefined,
    model: model.trim() || undefined,
  });

  return {
    page, token, provider, url, model, apiKey, confirm, test,
    setConfirm, setTest, setApiKey, choose, candidate,
    editUrl: edit(setUrl), editModel: edit(setModel), editKey: edit(setApiKey),
  };
}

// AiModel is where you choose which AI service the assistant talks to, and switch it
// on or off. Every choice is tested before it is used. A key typed here is saved in the
// agent's database (never returned by the API), so it survives restarts.
export function AiModel() {
  const form = useAiModelForm();
  const { state, error, needsSignIn, load } = form.page;
  return (
    <>
      <PageHeader title="AI model" description="Which AI service the assistant talks to. Free ones work for trying things out." />
      <SettingsGate needsSignIn={needsSignIn} rejected={form.token !== ""} onSignedIn={() => void load()} ready={!!state} error={error}>
        {state && <AiModelBody state={state} form={form} />}
      </SettingsGate>
    </>
  );
}

function AiModelBody({ state, form }: { state: AssistantSettingsState; form: ReturnType<typeof useAiModelForm> }) {
  const { page, provider, test, confirm, apiKey, candidate } = form;
  const { busy, error, notice, load, run, setNotice } = page;
  const preset = state.presets.find((p) => p.id === provider);
  const external = test ? test.external : !!preset && !preset.local;
  const keyHere = state.keySource ?? "";

  return (
    <Flex direction="column" gap="5">
      <InUseCard heading={state.status.enabled ? `${state.status.model} (${state.status.provider})` : "Off"}>
        <Text size="2" color="gray">
          {state.status.enabled ? `Conversations are sent to ${state.status.endpoint}.` : state.status.reason}
        </Text>
        {state.status.enabled && (
          <Flex mt="2">
            <Button size="1" variant="soft" color="gray" disabled={busy !== null} onClick={() => void run("off", async () => {
              await saveAssistantSettings({ ...state.settings, enabled: false }, "", false);
              setNotice("The assistant is off. Nothing is sent anywhere.");
              await load();
            })}>Switch off</Button>
          </Flex>
        )}
      </InUseCard>
      {notice && <Text size="2" color="green">{notice}</Text>}

      <ChooseSection
        value={provider}
        onValueChange={form.choose}
        ariaLabel="Which AI service"
        options={state.presets.map((option) => (
          <OptionCard
            key={option.id}
            value={option.id}
            label={option.label}
            title={`${option.label}${option.free ? " · free to try" : ""}`}
            hint={option.hint}
          >
            {provider === option.id && <ProviderFields option={option} form={form} keyHere={keyHere} />}
          </OptionCard>
        ))}
        footer={
          <>
            {error && <ErrorCallout>{error}</ErrorCallout>}
            {test && <TestCard result={test} />}
            {external && (
              <ExternalConfirm checked={confirm} onChange={form.setConfirm} label="I understand conversations will be sent to this service">
                I understand that what I say to the assistant, and what it reads from the agent, will be sent to this service outside this machine.
                {preset?.free && " Free services often keep and learn from what they receive, so use test data only."}
              </ExternalConfirm>
            )}
            <TestUseButtons
              busy={busy}
              blocked={external && !confirm}
              onTest={() => void run("test", async () => form.setTest(await testAssistantSettings(candidate(true), apiKey)))}
              onUse={() => void run("save", async () => {
                await saveAssistantSettings(candidate(true), apiKey, confirm);
                setNotice("Saved. The assistant is using it now.");
                form.setTest(null);
                form.setApiKey("");
                await load();
              })}
            >
              {keyHere === "entered" && (
                <Button variant="outline" color="gray" disabled={busy !== null} onClick={() => void run("key", async () => {
                  await forgetAssistantKey();
                  setNotice("The saved key was deleted.");
                  await load();
                })}>Delete saved key</Button>
              )}
            </TestUseButtons>
            <Text size="1" color="gray">“Use this” tests first and only switches if it works. The assistant asks before it changes anything, whichever service you use.</Text>
          </>
        }
      />
    </Flex>
  );
}

// The fields shown under the chosen service: its address (for "another service"), the
// model, and the API key when the service needs one.
function ProviderFields({ option, form, keyHere }: { option: Preset; form: ReturnType<typeof useAiModelForm>; keyHere: string }) {
  return (
    <Flex direction="column" gap="2" mt="2">
      {option.id === "openai" && (
        <TextField.Root value={form.url} onChange={(e) => form.editUrl(e.target.value)} placeholder="https://…/v1" aria-label="Service address" spellCheck={false} />
      )}
      <TextField.Root value={form.model} onChange={(e) => form.editModel(e.target.value)} placeholder={option.id === "anthropic" ? "Model (leave empty for the default)" : "Model name, from the service's own list"} aria-label="Model name" spellCheck={false} />
      {option.needsKey && (
        <>
          <TextField.Root type="password" autoComplete="off" value={form.apiKey} onChange={(e) => form.editKey(e.target.value)} placeholder={keyHere ? "API key (leave empty to keep the current one)" : "API key"} aria-label="API key" />
          <Text size="1" color="gray">
            {KEY_SOURCE_NOTES[keyHere]}
            A key typed here is saved on the agent's server (never shown again), so it survives restarts and is used by everyone signed in.
          </Text>
        </>
      )}
    </Flex>
  );
}

function TestCard({ result }: { result: AssistantTest }) {
  if (!result.ok) return <TestFailure error={result.error} />;
  return (
    <Callout.Root color="green" role="status">
      <Callout.Icon><Check size={16} /></Callout.Icon>
      <Callout.Text>
        It works: <Code variant="ghost">{result.model}</Code> on {result.endpoint} answered in {result.latencyMs} ms
        {result.reply ? <> (it said “{result.reply}”)</> : null}.
      </Callout.Text>
    </Callout.Root>
  );
}
