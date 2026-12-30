"""What coordinator.sh needs and a shell does badly: the settings of this server, DNS, and the
file in which the engine keeps its coordinator. Each command reads and prints text.

A key goes in and out on stdin and in files only: every user of the server can read a command line.
"""

import datetime
import hashlib
import ipaddress
import json
import os
import re
import socket
import sys
import tempfile


def replace_file(path, text, like=None):
    """Replaces a file in one step, with the owner and mode of another one."""
    fd, new = tempfile.mkstemp(dir=os.path.dirname(path), prefix=os.path.basename(path) + "-")  # 0600
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as f:
            f.write(text)
            f.flush()
            os.fsync(f.fileno())
        if like:
            of = os.stat(like)
            os.chmod(new, of.st_mode & 0o777)
            if hasattr(os, "chown"):
                os.chown(new, of.st_uid, of.st_gid)
        os.replace(new, path)
    except BaseException:
        os.unlink(new)
        raise


def setting(path, key):
    """Prints one setting of local-secrets.yml, or nothing."""
    import yaml  # it comes with Ansible

    with open(path, encoding="utf-8") as f:
        value = (yaml.safe_load(f) or {}).get(key)
    if value is True:
        value = "true"
    print(value or "")


def store(path):
    """Changes settings. stdin is JSON; null takes a setting away. All other lines stay as they are."""
    changes = json.load(sys.stdin)
    with open(path, encoding="utf-8") as f:
        lines = f.read().splitlines()
    lines = [line for line in lines if line.split(":", 1)[0].strip("'\" ") not in changes]
    # YAML reads JSON.
    lines += [f"{key}: {json.dumps(value)}" for key, value in changes.items() if value is not None]
    replace_file(path, "\n".join(lines) + "\n", like=path)


def addresses(host):
    try:
        found = socket.getaddrinfo(host, 443, type=socket.SOCK_STREAM)
    except (socket.gaierror, UnicodeError):
        return set()
    return {ipaddress.ip_address(address[4][0].split("%")[0]) for address in found}


def points_here(name, village):
    """Prints what is wrong with the DNS record of a name, or nothing. stdin is `ip -json address`.

    The addresses of the village count too: behind a router the server does not have them itself.
    """
    here = addresses(village)
    for interface in json.load(sys.stdin):
        here |= {ipaddress.ip_address(a["local"]) for a in interface.get("addr_info", []) if "local" in a}
    its = addresses(name)
    wrong = sorted(str(a) for a in its - here)
    if not its:
        print(f"There is no DNS record for {name}. Make one that points to this server. If you have just made it, wait some minutes and run this again.")
    elif wrong:
        print(f"{name} points to {', '.join(wrong)} in DNS, and that is not this server: {village} points to "
              f"{', '.join(sorted(map(str, addresses(village)))) or 'nothing'}. Correct the record. If you have just done that, wait some minutes and run this again.")


def member(path):
    """Prints how the engine stands with its coordinator (engine/sim/villagelink/file.go): the state,
    the address, the coordinator under which its road signs were set, and the hash of its key, with |
    between them. The state is "missing" without a file, and "bad" for one that the engine cannot use."""
    try:
        with open(path, encoding="utf-8") as f:
            m = json.load(f)
        fields = [m["state"], m.get("address", ""), m.get("signs_of", ""), m.get("key", "")]
        if any(not isinstance(x, str) or "|" in x or "\n" in x for x in fields):
            raise ValueError
    except FileNotFoundError:
        fields = ["missing", "", "", ""]
    except (ValueError, KeyError, TypeError, AttributeError):
        fields = ["bad", "", "", ""]
    if fields[3]:
        fields[3] = hashlib.sha256(fields[3].encode()).hexdigest()
    print("|".join(fields))


def join(path, address, signs_of):
    """Writes that file, so that the engine joins when it starts. stdin is what `salem-coordinator
    invite` or `rekey` says; one line of it is the invitation. Run it as the engine's user, while the
    engine is stopped."""
    invitations = []
    for line in sys.stdin:
        try:
            found = json.loads(line)
        except ValueError:
            continue
        if isinstance(found, dict) and found.get("address") == address and re.fullmatch("[0-9a-f]{64}", str(found.get("key"))):
            invitations.append(found)
    if len(invitations) != 1:
        sys.exit("The coordinator gave no invitation.")  # and not a word of what it said
    now = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    m = {"state": "asking", "address": address, "key": invitations[0]["key"], "since": now, "answer_read": True}
    if signs_of:
        m["signs_of"] = signs_of
    replace_file(path, json.dumps(m) + "\n")


def linked(name):
    """stdin is GET /states of the coordinator. Succeeds when a village is connected, or prints why not."""
    state = json.load(sys.stdin).get(name, {})
    if not state.get("connected"):
        print((state.get("reason") or {}).get("message", "it has not come yet"))
        sys.exit(1)


if __name__ == "__main__":
    commands = {"setting": setting, "store": store, "points-here": points_here, "member": member, "join": join, "linked": linked}
    commands[sys.argv[1]](*sys.argv[2:])
