"""Emit an SPDX 2.3 manifest for the shipped binary and its Go toolchain."""

import hashlib
import json
from pathlib import Path
import subprocess
import sys
import uuid

binary, version, arch = sys.argv[1:]
metadata = subprocess.check_output(["go", "version", "-m", binary], text=True)
go_version = metadata.splitlines()[0].split()[-1]
if any(line.split()[:1] == ["dep"] for line in metadata.splitlines()[1:]):
    raise SystemExit("Update the SPDX generator to record added module dependencies.")
copyright_notice = next(
    line for line in Path("NOTICE").read_text().splitlines() if line.startswith("Copyright ")
)
digest = hashlib.sha256(Path(binary).read_bytes()).hexdigest()
document = f"pkgtrace-{version}-linux-{arch}"
namespace = uuid.uuid5(uuid.NAMESPACE_OID, f"{document}:{digest}")
print(json.dumps({
    "spdxVersion": "SPDX-2.3",
    "dataLicense": "CC0-1.0",
    "SPDXID": "SPDXRef-DOCUMENT",
    "name": document,
    "documentNamespace": f"urn:uuid:{namespace}",
    "creationInfo": {
        "creators": ["Tool: pkgtrace-release"],
        "created": "1970-01-01T00:00:00Z",
    },
    "packages": [
        {
            "SPDXID": "SPDXRef-Pkgtrace",
            "name": "pkgtrace",
            "versionInfo": version,
            "downloadLocation": "NOASSERTION",
            "filesAnalyzed": False,
            "checksums": [{"algorithm": "SHA256", "checksumValue": digest}],
            "licenseConcluded": "Apache-2.0",
            "licenseDeclared": "Apache-2.0",
            "copyrightText": copyright_notice,
        },
        {
            "SPDXID": "SPDXRef-Go",
            "name": "Go standard library and toolchain",
            "versionInfo": go_version,
            "downloadLocation": "NOASSERTION",
            "filesAnalyzed": False,
            "licenseConcluded": "BSD-3-Clause",
            "licenseDeclared": "BSD-3-Clause",
            "copyrightText": "NOASSERTION",
        },
    ],
    "relationships": [
        {
            "spdxElementId": "SPDXRef-DOCUMENT",
            "relationshipType": "DESCRIBES",
            "relatedSpdxElement": "SPDXRef-Pkgtrace",
        },
        {
            "spdxElementId": "SPDXRef-Pkgtrace",
            "relationshipType": "STATIC_LINK",
            "relatedSpdxElement": "SPDXRef-Go",
        },
        {
            "spdxElementId": "SPDXRef-Go",
            "relationshipType": "BUILD_TOOL_OF",
            "relatedSpdxElement": "SPDXRef-Pkgtrace",
        },
    ],
}, indent=2))
