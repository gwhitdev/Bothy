#include <stdlib.h>
#include <string.h>
#include "shim.h"

/* A set of table names, kept as "a\0b\0". */
static void add(bset *s, const char *name) {
  if (!name || !*name || !strncmp(name, "sqlite_", 7)) return;
  int n = (int)strlen(name) + 1;
  if (s->len && !strcmp(s->buf + s->last, name)) return;
  for (int i = 0; i < s->len; i += (int)strlen(s->buf + i) + 1)
    if (!strcmp(s->buf + i, name)) { s->last = i; return; }
  if (s->len + n > s->cap) {
    int cap = (s->len + n) * 2 + 64;
    char *b = realloc(s->buf, cap);
    if (!b) abort();
    s->buf = b; s->cap = cap;
  }
  memcpy(s->buf + s->len, name, n);
  s->last = s->len; s->len += n;
}
void b_clear(bset *s) { s->len = s->last = 0; }
void b_mark(bconn *c, const char *name) { add(&c->writes, name); }

/* SQLite calls this while it prepares a statement. It names each table that
   the statement uses, also through a view, a join or a subquery. */
static int auth(void *p, int op, const char *a, const char *b, const char *d, const char *t) {
  bconn *c = p;
  switch (op) {
  case SQLITE_READ: add(&c->reads, a); break;
  case SQLITE_INSERT: case SQLITE_UPDATE: case SQLITE_DELETE: add(&c->writes, a); break;
  case SQLITE_PRAGMA:
    /* FTS5 reads data_version. It is harmless. */
    if (a && !strcmp(a, "data_version")) break; /* fall through */
  case SQLITE_ATTACH: case SQLITE_DETACH: case SQLITE_TRANSACTION: case SQLITE_SAVEPOINT:
    if (c->locked) return SQLITE_DENY;
  }
  return SQLITE_OK;
}

/* SQLite calls this for each row that changes, also through a trigger or a
   cascade. */
static void changed(void *p, int op, const char *db, const char *t, sqlite3_int64 id) { add(&((bconn *)p)->writes, t); }

int b_open(const char *path, bconn **out) {
  bconn *c = calloc(1, sizeof *c);
  if (!c) return SQLITE_NOMEM;
  *out = c;
  int rc = sqlite3_open_v2(path, &c->db, SQLITE_OPEN_READWRITE | SQLITE_OPEN_CREATE, 0);
  if (rc) return rc;
  sqlite3_extended_result_codes(c->db, 1);
  sqlite3_busy_timeout(c->db, 5000);
  sqlite3_db_config(c->db, SQLITE_DBCONFIG_DEFENSIVE, 1, 0);
  sqlite3_db_config(c->db, SQLITE_DBCONFIG_TRUSTED_SCHEMA, 0, 0);
  sqlite3_set_authorizer(c->db, auth, c);
  sqlite3_update_hook(c->db, changed, c);
  return SQLITE_OK;
}
int b_close(bconn *c) {
  int rc = sqlite3_close_v2(c->db);
  free(c->reads.buf); free(c->writes.buf); free(c);
  return rc;
}
int b_prepare(bconn *c, const char *sql, int n, sqlite3_stmt **st, int *tail) {
  const char *end = sql;
  int rc = sqlite3_prepare_v3(c->db, sql, n, SQLITE_PREPARE_PERSISTENT, st, &end);
  *tail = (int)(end - sql);
  return rc;
}
int b_text(sqlite3_stmt *s, int i, const char *p, int n) { return sqlite3_bind_text(s, i, n ? p : "", n, SQLITE_TRANSIENT); }
int b_blob(sqlite3_stmt *s, int i, const void *p, int n) { return n ? sqlite3_bind_blob(s, i, p, n, SQLITE_TRANSIENT) : sqlite3_bind_zeroblob(s, i, 0); }
int b_row(sqlite3_stmt *s, bval *v, int n) {
  int rc = sqlite3_step(s);
  if (rc != SQLITE_ROW) return rc;
  for (int i = 0; i < n; i++) {
    v[i].type = sqlite3_column_type(s, i);
    switch (v[i].type) {
    case SQLITE_INTEGER: v[i].i = sqlite3_column_int64(s, i); break;
    case SQLITE_FLOAT: v[i].f = sqlite3_column_double(s, i); break;
    case SQLITE_TEXT: v[i].p = sqlite3_column_text(s, i); v[i].n = sqlite3_column_bytes(s, i); break;
    case SQLITE_BLOB: v[i].p = sqlite3_column_blob(s, i); v[i].n = sqlite3_column_bytes(s, i); break;
    }
  }
  return rc;
}
