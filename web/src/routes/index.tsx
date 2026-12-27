/* oxlint-disable jsx-a11y/no-redundant-roles, jsx-a11y/no-interactive-element-to-noninteractive-role -- Safari can drop table semantics when the mobile layout changes display. */
import { createFileRoute } from "@tanstack/react-router";
import { ArrowUpRight, BusFront, Hourglass, MapPin, TriangleAlert, WifiOff } from "lucide-react";
import type { CSSProperties } from "react";

import { BoardClock } from "@components/board-clock";
import { Alert, AlertTitle } from "@components/ui/alert";
import { Separator } from "@components/ui/separator";
import type { Service } from "@lib/api";
import { useBoard } from "@lib/board";
import { useBoardPages } from "@lib/board-pages";
import { resolveTimeZone, timeLabel } from "@lib/time";

export const Route = createFileRoute("/")({
  validateSearch: ({ theme, timezone }: Record<string, unknown>) => ({
    theme: theme === "light" || theme === "dark" ? theme : undefined,
    timezone: resolveTimeZone(timezone),
  }),
  component: Board,
});

const statuses = {
  waiting: { label: "Waiting", icon: Hourglass },
  approaching: { label: "Approaching", icon: BusFront },
  arrived: { label: "Arrived", icon: MapPin },
  departed: { label: "Departed", icon: ArrowUpRight },
  unavailable: { label: "Tracking unavailable", icon: TriangleAlert },
} satisfies Record<Service["status"], { label: string; icon: typeof BusFront }>;

const feedNotices = {
  live: "",
  paused: "Live tracking paused",
  unavailable: "BusMinder feed unavailable",
};

function Board() {
  const { theme, timezone } = Route.useSearch();
  const { data, reconnecting } = useBoard();
  const title = data?.title ?? "Bus services";
  const count = data?.services.length ?? 0;
  const pages = useBoardPages(count);
  const boardingLabel = data?.services.some((service) => service.boardingPoint)
    ? data.boardingLabel
    : undefined;
  const hasSchedule = data?.services.some((service) => service.scheduledDeparture) ?? false;

  return (
    <div className="board-shell" data-theme={theme}>
      <header className="board-header">
        <div className="board-identity">
          <span className="bus-mark">
            <BusFront aria-hidden="true" />
          </span>
          <div className="board-heading">
            <h1>{title}</h1>
            {data?.subtitle ? <p>{data.subtitle}</p> : null}
          </div>
        </div>
        {data ? <BoardClock timeZone={timezone} /> : null}
      </header>

      <main className="board">
        {data ? (
          <>
            <div className="table-slot" ref={pages.slotRef}>
              <div
                className="table-frame"
                ref={pages.frameRef}
                style={{ height: pages.page?.height }}
              >
                <table
                  className="services"
                  aria-label={title}
                  role="table"
                  ref={pages.tableRef}
                  data-details={Boolean(boardingLabel) || hasSchedule}
                  style={{ "--service-count": count } as CSSProperties}
                >
                  <colgroup>
                    <col />
                    <col className="status-col" />
                    {boardingLabel ? <col className="boarding-col" /> : null}
                    {hasSchedule ? <col className="schedule-col" /> : null}
                  </colgroup>
                  <thead role="rowgroup">
                    <tr role="row">
                      <th scope="col" role="columnheader">
                        Service
                      </th>
                      <th scope="col" role="columnheader">
                        Live Status
                      </th>
                      {boardingLabel ? (
                        <th scope="col" role="columnheader" className="boarding-heading">
                          {boardingLabel}
                        </th>
                      ) : null}
                      {hasSchedule ? (
                        <th scope="col" role="columnheader" className="schedule-heading">
                          Scheduled Departure
                        </th>
                      ) : null}
                    </tr>
                  </thead>
                  <tbody role="rowgroup">
                    {data.services.map((service, index) => (
                      <ServiceRow
                        key={index}
                        service={service}
                        status={reconnecting ? "unavailable" : service.status}
                        boardingLabel={boardingLabel}
                        showSchedule={hasSchedule}
                        timeZone={timezone}
                      />
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            <footer className="board-footer">
              <Separator />
              <div className="footer-content">
                <output data-warning={reconnecting || data.feed === "unavailable"}>
                  {reconnecting ? "Board connection lost" : feedNotices[data.feed]}
                </output>
                <div className="footer-end">
                  {pages.total > 1 ? (
                    <span>
                      Page {pages.index + 1} of {pages.total}
                    </span>
                  ) : null}
                  <span>BusMinder</span>
                </div>
              </div>
            </footer>
          </>
        ) : reconnecting ? (
          <Alert className="board-notice">
            <WifiOff aria-hidden="true" />
            <AlertTitle>Board unavailable. Reconnecting…</AlertTitle>
          </Alert>
        ) : (
          <output className="board-loading">Loading bus services…</output>
        )}
      </main>
    </div>
  );
}

function ServiceRow({
  service,
  status,
  boardingLabel,
  showSchedule,
  timeZone,
}: {
  service: Service;
  status: Service["status"];
  boardingLabel?: string;
  showSchedule: boolean;
  timeZone?: string;
}) {
  const { name, route, qualifier, boardingPoint, boardingColor, scheduledDeparture } = service;
  const live = statuses[status];

  return (
    <tr role="row" data-status={status}>
      <th scope="row" role="rowheader" className="service">
        <span className="service-name">{name}</span>
        {qualifier || route ? (
          <span className="service-details">
            {qualifier ? <span className="service-qualifier">{qualifier}</span> : null}
            {route ? <span className="route-number">Route {route}</span> : null}
          </span>
        ) : null}
      </th>
      <td role="cell" className="status-cell">
        <span className="vehicle-status">
          <live.icon aria-hidden="true" />
          {live.label}
        </span>
      </td>
      {boardingLabel ? (
        <td role="cell" className="boarding-cell">
          {boardingPoint ? (
            <>
              <span className="mobile-label" aria-hidden="true">
                {boardingLabel}
              </span>
              <span
                className="boarding-point"
                style={{ "--boarding-color": boardingColor } as CSSProperties}
              >
                {boardingPoint}
              </span>
            </>
          ) : null}
        </td>
      ) : null}
      {showSchedule ? (
        <td role="cell" className="schedule-cell">
          {scheduledDeparture ? (
            <>
              <span className="mobile-label" aria-hidden="true">
                Scheduled Departure
              </span>
              <time dateTime={scheduledDeparture}>{timeLabel(scheduledDeparture, timeZone)}</time>
            </>
          ) : null}
        </td>
      ) : null}
    </tr>
  );
}
