# Deployment build

`dist/` contains the readable source used for local review and Git history.

```sh
npm install
npm run build:deploy
npm run package:deploy -- ../pitchlab-obfuscated.tar.gz
```

The deployment build is written to `.deploy/` and contains one minified JavaScript bundle with no source modules or source maps. Both `.deploy/` and the archived package are ignored by Git.
