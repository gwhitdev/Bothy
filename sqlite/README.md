`sqlite3.c` and `sqlite3.h` are SQLite 3.54.1 from the npm package better-sqlite3 13.2.0. SQLite is in the public domain.

To update it, replace both files with the amalgamation from <https://sqlite.org/download.html>. Then run `go test ./...`.
