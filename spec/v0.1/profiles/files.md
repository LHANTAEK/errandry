# Operation profile: files

Version 0.1 (draft). Used by the local binding.

## Resource names

`fs:` followed by an absolute directory path with a trailing slash, for example
`fs:/Users/me/Documents/meetings/`. A grant names a directory. It covers everything under it.

In a grant, `resource` is written as `fs:/abs/dir/*`.

## Resolving a path (core 5.1)

Given `args.path`:

1. It MUST be an absolute path with no empty, `.` or `..` component, no NUL, and at most 4096
   bytes. Otherwise `malformed`.
2. The enforcer finds the granted directory roots (the `P` of each `fs:P/*` pattern in the
   active grant) that are a component-wise prefix of the path. For each candidate permission it
   opens the root as a directory handle and walks the remaining components relative to that
   handle. **Symbolic links are refused**, in every component and at the target. 0.1 does not
   follow links at all, which removes a whole class of escapes.
3. The target of `fs.read`, `fs.overwrite` and `fs.delete` MUST be a regular file with exactly
   one hard link. The target of `fs.list` MUST be a directory.
4. The concrete resource name is `fs:` plus the path. The operation is performed through the
   same handle that was checked, never by opening the path string again.

A path that fails rule 2 or 3 is `no_permission`.

## Actions

| Action | Args | Effects | Notes |
|---|---|---|---|
| `fs.list` | `path` | `read` | Names and sizes in one directory. Names that start with a dot are counted, not shown. |
| `fs.read` | `path` | `read` | At most 1 MiB per call. |
| `fs.write` | `path`, `content` | `write` | Creates a new file with exclusive creation. Fails if anything exists at the path. |
| `fs.overwrite` | `path`, `content` | `irreversible` | Replaces an existing file. |
| `fs.delete` | `path` | `irreversible` | Removes one file. Never a directory. |

Creating a file is reversible (it can be removed and nothing was lost). Replacing or removing
content is not, so those are separate actions that need a count allowance or an approval.

## Facts

| Fact | Type | Value |
|---|---|---|
| `path` | string | The resolved path. |
| `ext` | string | Lowercased final extension without the dot, or empty. |
| `size` | integer | For writes: byte length of `content` in UTF-8. For others: 0. |
| `hidden` | string | `yes` if any component under the granted root starts with a dot, else `no`. |

## Charges

Every action charges `count` 1. `fs.write` and `fs.overwrite` also charge `bytes` equal to `size`.
A failed operation returns its charges.

`content` is text, at most 32768 bytes in 0.1.

## Rendering

`fs.read` on `fs:/Users/me/Documents/meetings/*` renders as "read files in
~/Documents/meetings". A count allowance renders as "at most N times". Constraints render as
their test: `ext in [md, txt]` renders as "only .md and .txt files".
