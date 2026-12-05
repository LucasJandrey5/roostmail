import assert from "node:assert/strict";
import { test } from "node:test";
import {
  addressDisplay,
  replyRecipients,
  replySubject,
  senderInitials,
} from "../src/features/mail/address-display.ts";

test("reply mailbox comes from the address, never angle brackets inside its name", () => {
  assert.equal(
    replyRecipients(
      [],
      '"Team <different@example.test>" <actual@example.test>',
    ),
    "actual@example.test",
  );
  assert.equal(
    replyRecipients(
      ['"Team <Help>" <reply@example.test>'],
      "from@example.test",
    ),
    "reply@example.test",
  );
  assert.equal(
    replyRecipients([String.raw`"Team \"Help\"" <reply@example.test>`]),
    "reply@example.test",
  );
});

test("reply keeps every explicit Reply-To and avoids guessing unsupported lists", () => {
  assert.equal(
    replyRecipients(
      ["one@example.test", '"Two, Team" <two@example.test>'],
      "from@example.test",
    ),
    "one@example.test, two@example.test",
  );
  for (const value of [
    '"Team <different@example.test>"',
    "One <one@example.test>, Two <two@example.test>",
    "one@example.test, Two <two@example.test>",
    "invalid",
    "",
  ]) {
    assert.equal(replyRecipients([], value), "");
  }
});

test("reply subjects get one leading Re prefix without changing the remaining text", () => {
  for (const value of [
    "Hello",
    "Re: Hello",
    "RE: Re: Hello",
    " re:re: Hello",
  ]) {
    assert.equal(replySubject(value), "Re: Hello");
  }
  assert.equal(replySubject("Regarding Re: Hello"), "Re: Regarding Re: Hello");
  assert.equal(replySubject(null), "Re: ");
});

test("initials preserve complete Unicode letters around emoji and combining characters", () => {
  assert.equal(senderInitials("A😀 Support"), "AS");
  assert.equal(senderInitials("e\u0301quipe"), "ÉQ");
  assert.equal(senderInitials("👩‍💻 Team"), "TE");
  assert.equal(senderInitials("日本語"), "日本");
});

test("display names preserve Unicode whitespace and quoted punctuation", () => {
  assert.equal(
    addressDisplay('"João\u00a0Silva" <sender@example.test>').label,
    "João\u00a0Silva",
  );
  assert.equal(
    addressDisplay(String.raw`"Team, \"Help\" \\ Office" <sender@example.test>`)
      .label,
    'Team, "Help" \\ Office',
  );
});
