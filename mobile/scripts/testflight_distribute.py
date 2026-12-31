#!/usr/bin/env python3
"""Hand an uploaded TestFlight build to an external tester group.

Waits for App Store Connect to finish processing the build, sets its "What to
Test" notes, submits it for beta review if Apple requires that, and adds it to
the group. Uses only the standard library plus the `openssl` CLI (for the
ES256 token signature), so it runs on a stock macOS runner.

Environment: ASC_KEY_ID, ASC_ISSUER_ID, ASC_KEY_PATH (path to the .p8 file).
"""
import argparse
import base64
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

API = "https://api.appstoreconnect.apple.com/v1/"


def b64url(raw):
    return base64.urlsafe_b64encode(raw).rstrip(b"=")


def token():
    now = int(time.time())
    header = {"alg": "ES256", "kid": os.environ["ASC_KEY_ID"], "typ": "JWT"}
    claims = {"iss": os.environ["ASC_ISSUER_ID"], "iat": now, "exp": now + 600, "aud": "appstoreconnect-v1"}
    message = b64url(json.dumps(header).encode()) + b"." + b64url(json.dumps(claims).encode())
    der = subprocess.run(
        ["openssl", "dgst", "-sha256", "-sign", os.environ["ASC_KEY_PATH"]],
        input=message, capture_output=True, check=True,
    ).stdout
    # openssl emits a DER ECDSA signature; JWT wants the raw 32-byte r || s.
    pos = 2 if der[1] < 0x80 else 2 + (der[1] & 0x7F)
    r_len = der[pos + 1]
    r = der[pos + 2:pos + 2 + r_len]
    pos += 2 + r_len
    s_len = der[pos + 1]
    s = der[pos + 2:pos + 2 + s_len]
    signature = r.lstrip(b"\0").rjust(32, b"\0") + s.lstrip(b"\0").rjust(32, b"\0")
    return (message + b"." + b64url(signature)).decode()


def call(method, path, params=None, body=None):
    url = API + path
    if params:
        url += "?" + urllib.parse.urlencode(params)
    data = json.dumps(body).encode() if body is not None else None
    headers = {"Authorization": "Bearer " + token()}
    if data is not None:
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(url, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=60) as response:
            raw = response.read()
            return response.status, (json.loads(raw) if raw else {})
    except urllib.error.HTTPError as error:
        raw = error.read()
        try:
            return error.code, json.loads(raw)
        except ValueError:
            return error.code, {"raw": raw.decode(errors="replace")}


def must(method, path, params=None, body=None):
    status, payload = call(method, path, params, body)
    if status >= 300:
        sys.exit("App Store Connect %s %s failed (%s): %s" % (method, path, status, json.dumps(payload)[:1000]))
    return payload


def single(items, what):
    if len(items) != 1:
        sys.exit("Expected exactly one %s, found %d" % (what, len(items)))
    return items[0]


def find_build(app_id, version, build_number):
    builds = must("GET", "builds", {
        "filter[app]": app_id,
        "filter[version]": build_number,
        "filter[preReleaseVersion.version]": version,
        "fields[builds]": "version,processingState,expired",
    })["data"]
    return builds[0] if builds else None


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--bundle-id", required=True)
    parser.add_argument("--version", required=True, help="marketing version, e.g. 1.2.3")
    parser.add_argument("--build-number", required=True)
    parser.add_argument("--group", required=True, help="name of the external tester group")
    parser.add_argument("--notes", default="", help="'What to Test' text shown to testers")
    parser.add_argument("--timeout", type=int, default=1800, help="seconds to wait for processing")
    parser.add_argument("--dry-run", action="store_true", help="look everything up but change nothing")
    args = parser.parse_args()

    app = single(must("GET", "apps", {"filter[bundleId]": args.bundle_id, "fields[apps]": "bundleId"})["data"], "app")
    group = single(must("GET", "betaGroups", {
        "filter[app]": app["id"], "filter[name]": args.group, "fields[betaGroups]": "name,isInternalGroup",
    })["data"], "tester group named %r" % args.group)
    print("App %s, group %s (%s)" % (app["id"], args.group, group["id"]))

    deadline = time.time() + args.timeout
    while True:
        build = find_build(app["id"], args.version, args.build_number)
        state = build["attributes"]["processingState"] if build else "NOT_FOUND"
        if state == "VALID":
            break
        if state in ("FAILED", "INVALID"):
            sys.exit("Build %s (%s) ended processing in state %s" % (args.version, args.build_number, state))
        if time.time() > deadline:
            sys.exit("Timed out waiting for build %s (%s) to finish processing (last state: %s)"
                     % (args.version, args.build_number, state))
        print("Waiting for build %s (%s): %s" % (args.version, args.build_number, state), flush=True)
        time.sleep(30)
    build_id = build["id"]
    print("Build %s (%s) is processed: %s" % (args.version, args.build_number, build_id))

    detail = must("GET", "builds/%s/buildBetaDetail" % build_id)["data"]["attributes"]
    external_state = detail.get("externalBuildState")
    print("External state: %s" % external_state)

    if args.dry_run:
        print("Dry run: not changing anything")
        return

    if args.notes:
        localizations = must("GET", "builds/%s/betaBuildLocalizations" % build_id)["data"]
        for localization in localizations:
            must("PATCH", "betaBuildLocalizations/%s" % localization["id"], body={"data": {
                "type": "betaBuildLocalizations", "id": localization["id"],
                "attributes": {"whatsNew": args.notes},
            }})
        if not localizations:
            must("POST", "betaBuildLocalizations", body={"data": {
                "type": "betaBuildLocalizations",
                "attributes": {"locale": "en-AU", "whatsNew": args.notes},
                "relationships": {"build": {"data": {"type": "builds", "id": build_id}}},
            }})
        print("Set 'What to Test' notes")

    must("POST", "betaGroups/%s/relationships/builds" % group["id"],
         body={"data": [{"type": "builds", "id": build_id}]})
    print("Added build to %s" % args.group)

    if external_state == "READY_FOR_BETA_SUBMISSION":
        status, payload = call("POST", "betaAppReviewSubmissions", body={"data": {
            "type": "betaAppReviewSubmissions",
            "relationships": {"build": {"data": {"type": "builds", "id": build_id}}},
        }})
        if status < 300:
            print("Submitted build for beta review")
        else:
            # The build is already in the group; say why review was not started
            # instead of failing the release.
            print("::warning::Could not submit build for beta review (%s): %s" % (status, json.dumps(payload)[:600]))
    else:
        print("No beta review submission needed")


if __name__ == "__main__":
    main()
