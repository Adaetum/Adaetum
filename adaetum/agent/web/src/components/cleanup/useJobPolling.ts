import { useEffect, useEffectEvent, useState } from "react";
import { Job, getJob } from "../../lib/cleanupApi";

// Polls a cleanup job once a second while `jobId` is set (the caller clears it
// when the run ends). `onFinished` is called once the job leaves the running state; it is read through an effect event so a new callback
// identity does not restart the polling.
export function useJobPolling(jobId: string | null, onFinished: () => void) {
  const [job, setJob] = useState<Job | null>(null);
  const [pollError, setPollError] = useState<string | null>(null);
  const finished = useEffectEvent(onFinished);

  useEffect(() => {
    if (!jobId) return;
    let stopped = false;
    const poll = async () => {
      try {
        const latest = await getJob(jobId);
        if (stopped) return;
        setJob(latest);
        if (latest.state !== "running") finished();
      } catch (error) {
        if (!stopped) setPollError(error instanceof Error ? error.message : String(error));
      }
    };
    poll();
    const timer = setInterval(poll, 1000);
    return () => {
      stopped = true;
      clearInterval(timer);
    };
  }, [jobId]);

  return { job, pollError };
}
