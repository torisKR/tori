# Contributing to Tori

Tori is a separate MIT-licensed derivative of Alma, with original copyrights
and applicable third-party notices retained. Changes should target this
repository, not the upstream maintainer's infrastructure or release channels.

- Work from the pinned, reviewed source baseline in the import record.
- Keep app source layout, and document intentionally excluded material.
- Add an independent regression test and run applicable local checks.
- Use a pull request with source/provenance and build scope; do not merge
  until the relevant CI checks and review pass.
- Do not include private agent logs, credentials, protected media, existing
  upstream service identities or unverified release artifacts.
- Native, performance, and real provider compatibility require actual tests;
  clearly distinguish source verification from build/run and benchmark claims.
