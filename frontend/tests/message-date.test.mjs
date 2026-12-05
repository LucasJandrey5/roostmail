import assert from "node:assert/strict";
import { test } from "node:test";
import {
  createMessageDateFormatter,
  millisecondsUntilNextDay,
} from "../src/features/mail/message-date.ts";

test("Brazil and US formats cover today, this year and previous years", (t) => {
  const previousZone = process.env.TZ;
  process.env.TZ = "America/Sao_Paulo";
  t.after(() => {
    process.env.TZ = previousZone;
  });
  const now = new Date("2026-12-06T01:00:00Z"); // Dec 5 in the browser.
  const brazil = createMessageDateFormatter("pt-BR", now);
  const us = createMessageDateFormatter("en-US", now);
  for (const [timestamp, br, en] of [
    ["2026-12-05T17:30:00Z", "14:30", "2:30 PM"],
    ["2026-12-04T17:30:00Z", "04/12", "12/04"],
    ["2025-12-05T17:30:00Z", "05/12/2025", "12/05/2025"],
    ["2026-12-05T03:00:00Z", "00:00", "12:00 AM"],
    ["2026-12-05T15:00:00Z", "12:00", "12:00 PM"],
    ["2027-12-05T17:30:00Z", "05/12/2027", "12/05/2027"],
  ]) {
    assert.equal(brazil(timestamp), br);
    assert.equal(us(timestamp), en);
  }
  assert.equal(brazil("invalid"), "");
});

test("calendar boundaries use the browser zone rather than the UTC date or year", (t) => {
  const previousZone = process.env.TZ;
  t.after(() => {
    process.env.TZ = previousZone;
  });
  const timestamp = "2026-12-31T23:30:00Z";
  for (const [zone, now, expected] of [
    ["America/Sao_Paulo", "2027-01-01T02:59:59Z", "20:30"],
    ["America/Sao_Paulo", "2027-01-01T03:00:00Z", "31/12/2026"],
    ["UTC", "2027-01-01T00:00:00Z", "31/12/2026"],
    ["Asia/Tokyo", "2027-01-01T00:00:00Z", "08:30"],
    ["America/Los_Angeles", "2027-01-01T07:59:59Z", "15:30"],
    ["America/Los_Angeles", "2027-01-01T08:00:00Z", "31/12/2026"],
  ]) {
    process.env.TZ = zone;
    assert.equal(
      createMessageDateFormatter("pt-BR", new Date(now))(timestamp),
      expected,
      zone,
    );
  }
});

test("midnight scheduling follows 23/25 hour DST days", (t) => {
  const previousZone = process.env.TZ;
  process.env.TZ = "America/New_York";
  t.after(() => {
    process.env.TZ = previousZone;
  });
  assert.equal(
    millisecondsUntilNextDay(new Date("2026-03-08T05:00:00Z")),
    23 * 60 * 60 * 1000,
  );
  assert.equal(
    millisecondsUntilNextDay(new Date("2026-11-01T04:00:00Z")),
    25 * 60 * 60 * 1000,
  );
  assert.equal(
    millisecondsUntilNextDay(new Date("2027-01-01T04:59:59Z")),
    1000,
  );
});
