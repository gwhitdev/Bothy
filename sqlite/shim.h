#include "sqlite3.h"
typedef struct { int type; sqlite3_int64 i; double f; const void *p; int n; } bval;
typedef struct { char *buf; int len, cap, last; } bset;
typedef struct { sqlite3 *db; bset reads, writes; int locked; } bconn;
int b_open(const char *path, bconn **out);
int b_close(bconn *c);
void b_clear(bset *s);
void b_mark(bconn *c, const char *name);
int b_prepare(bconn *c, const char *sql, int n, sqlite3_stmt **st, int *tail);
int b_text(sqlite3_stmt *s, int i, const char *p, int n);
int b_blob(sqlite3_stmt *s, int i, const void *p, int n);
int b_row(sqlite3_stmt *s, bval *v, int n);
