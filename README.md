# apidiffx

Command line tool to help prevent breaking API changes from being merged.
The `apidiffx` command is essentially a convenience wrapper around `golang.org/x/exp/apidiff`, hence the name.

## Usage

Running the command by itself will print all differences between the local module and the @latest version of the module in the remote repository:
```
apidiffx
```

### Configuring a non-zero exit code

The `error` flag is used to specify when the command should throw a non-zero exit code.
This can be used to integrate `apidiffx` into a build pipeline -- for example, to cause the build to fail when breaking changes are detected:
```
apidiffx -error=breaking
```

### Compare against a specific version or commit

The `compare` flag is used to specify a particular version tag/commit to compare against.
The tag works similarly to using [go get](https://go.dev/ref/mod#go-get):
```
apidiffx -compare=v2.0.5
```

#### Example
```
go-parallel (v0.6.0) % apidiffx -compare=v0.5.0
Incompatible changes:
- ./parallel.StrategyAtomicCounter: removed
- ./parallel.StrategyContiguousBlocks: removed
Compatible changes:
- ./parallel.StrategyFetchNextIndex: added
- ./parallel.StrategyPreassignIndices: added
```
