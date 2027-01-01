# Earlier versions of the specifications

Ten sealed versions used to have a folder each here. They were removed when each specification became one folder, edited in place. Nothing was lost: each is still in git's history, unchanged.

The commit `4ff02e28714688d65055ab0f0612dd3f68403a7b` is the last one on `main` that holds all ten. To get a version back into a folder outside the checkout:

```sh
mkdir /tmp/old-spec
git archive 4ff02e28714688d65055ab0f0612dd3f68403a7b docs/specs/judge-1.0 | tar -x -C /tmp/old-spec
cd /tmp/old-spec/docs/specs/judge-1.0 && shasum -a 256 -c KIT.sha256
```

Each folder holds a `KIT.sha256`, which lists the digest of every other file in it. The table gives the commit that added it to `main`, the folder's git tree at the commit above, and the SHA-256 of `KIT.sha256` itself. The tree id names the folder's exact content, and the last column lets you check the digest file without trusting git.

| Folder | Sealed on `main` by | Git tree | SHA-256 of its `KIT.sha256` |
|---|---|---|---|
| `docs/specs/judge-1.0/` | `6c99f0b1067c9d17c0238774cfc5bbb874b6f134` | `7a0a1bca79447833c6b58a07eb83bf7a2e66cb86` | `f0b3302e8a5f14f73ec084c37099d278b286712c4dae349a7cf0c8e9808cf016` |
| `docs/specs/conformance-collection-1.0/` | `32c5cb7276c096a68d9b85695ed1211c69350d42` | `f059c03e25f41a28eb627f0313bd2aa4d6ba4cd1` | `9dc27d6b65778d97b5b767f9176a7721d8096f5aed7bb7c4d064f10583a3d0e5` |
| `docs/specs/conformance-collection-1.1/` | `22cea99fea7f57499043559251e6794e56af76b5` | `9f7ec31d19613ecae06ed7e5eb147eebd0f4d894` | `54d3b169c31d86b183a65603312b30acd3faa30ade8019a1bbb843b40987fd46` |
| `docs/specs/conformance-collection-1.2/` | `400f51035df21d241e049ed9eb92d9462908170f` | `c5ee86a65faf3f7931ab3bc3b2fb559610460028` | `4594797c7559400142bf3f4b51e1d24840f0dbfe92ed1273cf70b731bd72d7dd` |
| `docs/specs/conformance-collection-1.3/` | `3889dcfbea5533dc70c7514930a86ec63ad6a6ef` | `4348ca3252a0c0500039f4078380a58a1074a17f` | `4cb9f6226e860639bac47dbc930a3f5156cf27fc530018adf30bb60ede0d2c1a` |
| `docs/specs/conformance-collection-1.4/` | `46b27174bdefec9d004a3a26255050f1f8e654ce` | `22d81a7d178621b4f5a5f137d6c808175bd33d2f` | `759c13a41b97410642ababbd573cbdc57ede8c7762e4884a65fb341b9259f8ed` |
| `docs/specs/conformance-collection-1.5/` | `231d2ee5e3e4360e08d6e480e2a5a84892903b0d` | `3869ed04a3f6a0fe54c45427a22ef69ea354a631` | `2c5402dc83ed05959878c6b8fc6d66a250397ffd92072b5874173adb33b64e87` |
| `docs/specs/steering-collection-1.0/` | `3889dcfbea5533dc70c7514930a86ec63ad6a6ef` | `8c0a5dc810ce5ae55aac95d160593ccd7492db3c` | `7a505b0e7c840d9316b9de7d946237db3c1b22b4cd91e29c7a77e9b39ba332e2` |
| `docs/specs/steering-collection-1.1/` | `46b27174bdefec9d004a3a26255050f1f8e654ce` | `f3cc8f02420eea5ec5692ec22d5ced68ef08f499` | `83eef4c4050ee9292ca00d0525350326fdc69706fa2325ac4b407931d1d6ddf4` |
| `docs/specs/steering-collection-1.2/` | `231d2ee5e3e4360e08d6e480e2a5a84892903b0d` | `740e16277d41e44277303dbf25101cd266db0d24` | `8659b6f2a1bb9ca99b7ca0df32f90a2cc35379f93fb0a3cfad8a63486d40a0ce` |

`testdata/collection-subject/`, the synthetic subject those versions' recordings came from, was removed with them. The same commit holds it.

## Notes that stay here

- **Errata notes** (`*-errata.md`). These still bind. The current conformance and steering specifications say which rulings carry over, and the judge's change list says the same of its own.
- **Findings notes** (`*-findings.md`) and **seal notes** (`*-seal.md`). These are records. They say what real subjects showed, and what was ratified and when.

A note, a plan or a review that cites a file in a removed folder means the file as it was. Read it at the commit above.

## Formats

The engine still reads the older file formats that its specification accepts. A sample of each is in `testdata/formats/`, whose `README.md` names the file each one was copied from.
