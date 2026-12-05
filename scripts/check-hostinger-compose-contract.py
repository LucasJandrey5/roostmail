#!/usr/bin/env python3
"""Check the public send schema without credentials, mailbox reads or writes."""
import hashlib
import json
import sys
import urllib.error
import urllib.request

URL = "https://api.mail.hostinger.com/openapi/openapi.json"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def main():
    request = urllib.request.Request(URL, headers={
        "User-Agent": "Mozilla/5.0 RoostMail-Composer-Contract/1.0",
        "Accept": "application/json",
    })
    try:
        with urllib.request.build_opener(NoRedirect()).open(request, timeout=20) as response:
            raw = response.read((2 << 20) + 1)
        if len(raw) > 2 << 20:
            raise ValueError("schema_too_large")
        schema = json.loads(raw)
        schemas = schema["components"]["schemas"]
        send = schemas["V1.Send.Request"]
        attachment = schemas["V1.Send.Attachment"]
        operation = schema["paths"]["/api/v1/mailboxes/{mailboxResourceId}/send"]["post"]
        for field in ("text", "html"):
            if send["properties"][field]["type"] != "string":
                raise ValueError("body_contract_changed")
        for field in ("to", "cc", "bcc"):
            if send["properties"][field]["items"]["format"] != "email":
                raise ValueError("recipient_contract_changed")
        if send["properties"]["attachments"]["items"]["$ref"] != "#/components/schemas/V1.Send.Attachment":
            raise ValueError("attachment_reference_changed")
        if not {"filename", "content"}.issubset(attachment["required"]):
            raise ValueError("attachment_required_fields_changed")
        for field in ("filename", "content", "contentType"):
            if attachment["properties"][field]["type"] != "string":
                raise ValueError("attachment_field_changed")
        if "base64" not in attachment["properties"]["content"]["description"].lower() or "204" not in operation["responses"]:
            raise ValueError("acceptance_or_encoding_contract_changed")
        print(json.dumps({
            "source": URL, "openapi_version": schema["info"]["version"],
            "schema_sha256": hashlib.sha256(raw).hexdigest(),
            "checked": ["to", "cc", "bcc", "text", "html", "base64_attachments", "204_acceptance"],
            "draft_or_upload_paths": [path for path in schema["paths"] if any(word in path.lower() for word in ("draft", "upload"))],
            "attachment_numeric_bounds": {key: value for key, value in send["properties"]["attachments"].items() if key in ("maxItems", "maxLength", "maximum")},
            "live_send": "not_performed",
        }, indent=2))
    except (urllib.error.URLError, TimeoutError, KeyError, ValueError) as error:
        # Public-schema failures must fail verification, never look like a pass.
        print("Hostinger compose contract check failed: " + str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
