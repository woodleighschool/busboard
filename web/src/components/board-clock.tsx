import { TZDate } from "@date-fns/tz";
import { format } from "date-fns";
import { useEffect, useState } from "react";

import { AnimatedNumber } from "@components/ui/animated-number";

export function BoardClock({ timeZone }: { timeZone?: string }) {
  const [now, setNow] = useState(() => new Date());
  const local = timeZone ? new TZDate(now, timeZone) : now;

  useEffect(() => {
    let timer: number;
    function sync() {
      const time = new Date();
      setNow(time);
      window.clearTimeout(timer);
      timer = window.setTimeout(sync, 60_000 - (time.getTime() % 60_000));
    }

    sync();
    window.addEventListener("pageshow", sync);
    document.addEventListener("visibilitychange", sync);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("pageshow", sync);
      document.removeEventListener("visibilitychange", sync);
    };
  }, []);

  return (
    <div className="board-clock">
      <time dateTime={now.toISOString()} aria-label={format(local, "h:mm aaa")}>
        <span aria-hidden="true">
          <AnimatedNumber
            value={local.getMinutes()}
            prefix={`${format(local, "h")}:`}
            locales="en-GB"
            format={{ minimumIntegerDigits: 2, useGrouping: false }}
            spinTiming={{ duration: 320, easing: "ease-out" }}
            willChange={false}
          />{" "}
          <small>{format(local, "aaa")}</small>
        </span>
      </time>
      <span className="board-date">{format(local, "EEEE d MMMM")}</span>
    </div>
  );
}
