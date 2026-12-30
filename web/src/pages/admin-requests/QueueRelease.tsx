import type { MediaRequest } from "@/api/types";
import { useAppLanguage, useT } from "@/i18n";

const SEPARATOR = " · ";

/** Only display the server's estimate. A provider day is not a local instant. */
export function QueueRelease({
  request,
  detail = false,
}: {
  request: MediaRequest;
  detail?: boolean;
}) {
  const t = useT();
  const locale = useAppLanguage();
  const info = request.queue_release;
  if (!info) return null;
  const movie = request.media_type === "movie";
  if (!info.waiting) {
    if (
      info.kind !== "unknown" ||
      request.status === "downloading" ||
      request.targets?.some(
        (target) =>
          target.status === "downloading" || (target.status === "queued" && target.download),
      )
    )
      return null;
    return (
      <p className="text-muted-foreground text-xs">
        {movie
          ? t("web.admin.upcomingRequests.unknownMovie")
          : t("web.admin.upcomingRequests.unknownSeries")}
        {detail ? SEPARATOR + t("web.admin.upcomingRequests.unverifiedReason") : null}
      </p>
    );
  }
  const label = info.season_number
    ? t("web.admin.upcomingRequests.season") +
      " " +
      new Intl.NumberFormat(locale).format(info.season_number)
    : !movie
      ? t("web.admin.upcomingRequests.series")
      : info.kind === "physical"
        ? t("web.admin.upcomingRequests.physical")
        : info.kind === "digital"
          ? t("web.admin.upcomingRequests.digital")
          : t("web.admin.upcomingRequests.homeTbd");
  const date = info.eligible_on
    ? new Intl.DateTimeFormat(locale, {
        month: "short",
        day: "numeric",
        year: "numeric",
        timeZone: "UTC",
      }).format(new Date(info.eligible_on + "T00:00:00Z"))
    : t("web.admin.upcomingRequests.tbd");
  const countdown =
    info.days_until != null
      ? new Intl.RelativeTimeFormat(locale).format(info.days_until, "day")
      : null;
  return (
    <div className="space-y-1 text-sm">
      <p className="font-medium">{[label, date, countdown].filter(Boolean).join(SEPARATOR)}</p>
      {detail ? (
        <p className="text-muted-foreground">
          {movie
            ? t("web.admin.upcomingRequests.homeReason")
            : t("web.admin.upcomingRequests.seriesReason")}
        </p>
      ) : null}
    </div>
  );
}
