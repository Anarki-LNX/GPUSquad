// A model on its way onto the cards: the number counts up smoothly and the plate
// fills with it. When a card fails, the plate says so and stays until dismissed.
import { useEffect, useRef, useState } from "react";
import { Icon } from "../lib/icons";
import { cancelJob, nameOf } from "../lib/server";
import { settings, useNumber, useText } from "../lib/settings";
import { useStore } from "../lib/store";
import { type Fleet } from "../lib/fleet";
import type { Job } from "../lib/types";

/** Follows a value that arrives in steps, fast at first and then gently. */
function useGlide(target: number): number {
  const still = useStore(settings, (s) => s.motion === "none");
  const [shown, setShown] = useState(target);
  const now = useRef(target);
  useEffect(() => {
    let frame = 0;
    let last = performance.now();
    const step = (time: number) => {
      now.current += (target - now.current) * (1 - Math.exp((last - time) / 350));
      last = time;
      if (still || Math.abs(target - now.current) < 0.05) now.current = target;
      else frame = requestAnimationFrame(step);
      setShown(now.current);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [target, still]);
  return shown;
}

export function LoadingHead({ job, state, tone, layers }: { job: Job; state: Fleet; tone: number; layers: number }) {
  const t = useText();
  const n = useNumber();
  const percent = useGlide(job.total ? Math.min(100, (job.done / job.total) * 100) : 0);
  return (
    <article className="head" data-tone={tone} data-loading={!job.error} data-failed={!!job.error} style={{ "--part": percent / 100 } as React.CSSProperties}>
      <i className="fill" />
      <div>
        <h2>{nameOf(state, job.modelId)}</h2>
        {job.error && <p className="warning" role="alert">{t(`error.${job.error}`)}</p>}
        <div className="actions"><button className="quiet" onClick={() => void cancelJob(job.id)}><Icon name="close" />{t(job.error ? "machine.dismiss" : "machine.cancel")}</button></div>
      </div>
      {!job.error && <p className="speed"><b>{n(Math.floor(percent))}<em>%</em></b>
        <span>{job.done >= job.total ? t("machine.checking") : t("machine.loading", { done: n((percent / 100) * job.total / 1024, 1), total: n(job.total / 1024, 1) })}</span></p>}
      <i className="plug" data-plug={job.modelId} style={{ "--layers": layers } as React.CSSProperties} />
    </article>
  );
}
