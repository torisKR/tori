/* Original synthetic standalone SQLite host fixture for independent Tori.
 * No user database, app, model, Node addon or network. */
#include "sqlite3.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static sqlite3 *db = NULL;

static void fail(const char *what) {
    fprintf(stderr, "Tori vec host fixture failed: %s\n", what);
    if (db != NULL) {
        fprintf(stderr, "SQLite error: %s\n", sqlite3_errmsg(db));
        sqlite3_close_v2(db);
    }
    exit(1);
}

static void exec_ok(const char *sql) {
    char *err = NULL;
    int rc = sqlite3_exec(db, sql, NULL, NULL, &err);
    if (rc != SQLITE_OK) {
        fprintf(stderr, "SQLite operation refused: %s\n", err ? err : "(no detail)");
        sqlite3_free(err);
        fail("synthetic SQL operation");
    }
    sqlite3_free(err);
}

static sqlite3_stmt *one(const char *sql) {
    sqlite3_stmt *stmt = NULL;
    if (sqlite3_prepare_v2(db, sql, -1, &stmt, NULL) != SQLITE_OK ||
        sqlite3_step(stmt) != SQLITE_ROW) {
        if (stmt != NULL) sqlite3_finalize(stmt);
        fail("synthetic scalar query");
    }
    return stmt;
}

static void finish_one(sqlite3_stmt *stmt) {
    if (sqlite3_step(stmt) != SQLITE_DONE || sqlite3_finalize(stmt) != SQLITE_OK)
        fail("synthetic scalar has extra rows or failed");
}

static void expect_int(const char *sql, sqlite3_int64 expected) {
    sqlite3_stmt *stmt = one(sql);
    if (sqlite3_column_type(stmt, 0) != SQLITE_INTEGER ||
        sqlite3_column_int64(stmt, 0) != expected) {
        sqlite3_finalize(stmt);
        fail("integer mismatch");
    }
    finish_one(stmt);
}

static void expect_text(const char *sql, const char *expected) {
    sqlite3_stmt *stmt = one(sql);
    const unsigned char *value = sqlite3_column_text(stmt, 0);
    if (value == NULL || strcmp((const char *)value, expected) != 0) {
        sqlite3_finalize(stmt);
        fail("text mismatch");
    }
    finish_one(stmt);
}

static void expect_float(const char *sql, double expected) {
    sqlite3_stmt *stmt = one(sql);
    if (sqlite3_column_type(stmt, 0) != SQLITE_FLOAT ||
        sqlite3_column_double(stmt, 0) != expected) {
        sqlite3_finalize(stmt);
        fail("cosine score mismatch");
    }
    finish_one(stmt);
}

static void expect_null(const char *sql) {
    sqlite3_stmt *stmt = one(sql);
    if (sqlite3_column_type(stmt, 0) != SQLITE_NULL) {
        sqlite3_finalize(stmt);
        fail("zero-norm score is not SQLite NULL");
    }
    finish_one(stmt);
}

static void check_debug(void) {
    const char *expected =
        "Version: v0.1.7-alpha.2\n"
        "Date: 2025-01-10T22:55:07Z+0000\n"
        "Commit: bdc336d1cf2a2222b6227784bd30c6631603279b\n"
#ifdef _WIN32
        "Build flags:  ";
#else
        "Build flags:  neon";
#endif
    expect_text("SELECT vec_debug()", expected);
}

int main(int argc, char **argv) {
    /* The reviewed runner driver provides only the exact freshly built,
     * digest-verified absolute extension leaf. No path search or fallback. */
    if (argc != 2) return 2;
    if (strcmp(sqlite3_libversion(), "3.50.2") != 0 ||
        sqlite3_libversion_number() != 3050002 ||
        strcmp(sqlite3_sourceid(),
               "2025-06-28 14:00:48 2af157d77fb1304a74176eaee7fbc7c7e932d946bf25325e9c26c91db19e3079") != 0)
        fail("unexpected pinned SQLite source");

    if (sqlite3_open_v2(":memory:", &db,
                        SQLITE_OPEN_READWRITE | SQLITE_OPEN_CREATE | SQLITE_OPEN_MEMORY,
                        NULL) != SQLITE_OK)
        fail("open synthetic in-memory DB");
    const char *file = sqlite3_db_filename(db, "main");
    const char *name = sqlite3_db_name(db, 0);
    /* The pinned SQLite API explicitly permits NULL or an empty filename
     * for an in-memory main DB. Also verify main exists and is writable. */
    if (name == NULL || strcmp(name, "main") != 0 ||
        sqlite3_db_readonly(db, "main") != 0 ||
        (file != NULL && file[0] != '\0')) fail("database is not in-memory");
    exec_ok("PRAGMA temp_store=MEMORY");
    int enabled = 0;
    if (sqlite3_db_config(db, SQLITE_DBCONFIG_ENABLE_LOAD_EXTENSION, 1, &enabled) != SQLITE_OK ||
        !enabled)
        fail("enable explicit C-only extension loading");
    char *err = NULL;
    int load_rc = sqlite3_load_extension(db, argv[1], "sqlite3_vec_init", &err);
    if (load_rc != SQLITE_OK) {
        fprintf(stderr, "Explicit vec0 load refused: %s\n", err ? err : "(no detail)");
        sqlite3_free(err);
        fail("exact extension entrypoint");
    }
    sqlite3_free(err);
    if (sqlite3_db_config(db, SQLITE_DBCONFIG_ENABLE_LOAD_EXTENSION, 0, &enabled) != SQLITE_OK ||
        enabled)
        fail("disable extension loading");
    expect_text("SELECT vec_version()", "v0.1.7-alpha.2");
    check_debug();

    /* Exact initial app DDL. Dimension adjustment below is fresh/empty only. */
    exec_ok("CREATE VIRTUAL TABLE IF NOT EXISTS memory_embeddings USING vec0("
            "memory_id TEXT PRIMARY KEY, embedding FLOAT[1536])");
    expect_int("SELECT count(*) FROM memory_embeddings", 0);
    expect_int("SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN "
               "('memory_embeddings_chunks','memory_embeddings_vector_chunks00','memory_embeddings_rowids')", 3);
    exec_ok("DROP TABLE memory_embeddings");
    exec_ok("CREATE VIRTUAL TABLE memory_embeddings USING vec0("
            "memory_id TEXT PRIMARY KEY, embedding FLOAT[3])");

    exec_ok("INSERT INTO memory_embeddings(memory_id,embedding) VALUES('a','[1,0,0]')");
    exec_ok("INSERT INTO memory_embeddings(memory_id,embedding) VALUES('b','[0,1,0]')");
    exec_ok("INSERT INTO memory_embeddings(memory_id,embedding) VALUES('c','[-1,0,0]')");
    exec_ok("INSERT INTO memory_embeddings(memory_id,embedding) VALUES('z','[0,0,0]')");
    expect_text("SELECT typeof(embedding) FROM memory_embeddings WHERE memory_id='a'", "blob");
    expect_int("SELECT length(embedding) FROM memory_embeddings WHERE memory_id='a'", 12);
    expect_text("SELECT hex(embedding) FROM memory_embeddings WHERE memory_id='a'", "0000803F0000000000000000");
    expect_int("SELECT vec_length(embedding) FROM memory_embeddings WHERE memory_id='a'", 3);
    expect_float("SELECT 1.0-vec_distance_cosine(embedding,'[1,0,0]') FROM memory_embeddings WHERE memory_id='a'", 1);
    expect_float("SELECT 1.0-vec_distance_cosine(embedding,'[1,0,0]') FROM memory_embeddings WHERE memory_id='b'", 0);
    expect_float("SELECT 1.0-vec_distance_cosine(embedding,'[1,0,0]') FROM memory_embeddings WHERE memory_id='c'", -1);
    expect_null("SELECT 1.0-vec_distance_cosine(embedding,'[1,0,0]') FROM memory_embeddings WHERE memory_id='z'");
    expect_text("SELECT group_concat(memory_id,',') FROM "
                "(SELECT memory_id,1.0-vec_distance_cosine(embedding,'[1,0,0]') AS score "
                "FROM memory_embeddings WHERE score>=0 ORDER BY score DESC,memory_id ASC LIMIT 10)",
                "a,b");

    /* Exact virtual table rejects a mismatched dimension. */
    err = NULL;
    if (sqlite3_exec(db, "INSERT INTO memory_embeddings(memory_id,embedding) VALUES('bad','[1,0]')",
                     NULL, NULL, &err) == SQLITE_OK) fail("dimension mismatch accepted");
    sqlite3_free(err);
    expect_int("SELECT count(*) FROM memory_embeddings", 4);
    expect_int("SELECT count(*) FROM memory_embeddings_rowids WHERE id='bad'", 0);

    exec_ok("BEGIN IMMEDIATE");
    exec_ok("INSERT INTO memory_embeddings(memory_id,embedding) VALUES('rollback','[0,0,1]')");
    exec_ok("UPDATE memory_embeddings SET embedding='[0,0,1]' WHERE memory_id='a'");
    exec_ok("ROLLBACK");
    expect_text("SELECT hex(embedding) FROM memory_embeddings WHERE memory_id='a'", "0000803F0000000000000000");
    expect_int("SELECT count(*) FROM memory_embeddings_rowids WHERE id='rollback'", 0);
    exec_ok("UPDATE memory_embeddings SET embedding='[0,0,1]' WHERE memory_id='a'");
    expect_text("SELECT hex(embedding) FROM memory_embeddings WHERE memory_id='a'", "00000000000000000000803F");
    exec_ok("DELETE FROM memory_embeddings WHERE memory_id='b'");
    expect_int("SELECT count(*) FROM memory_embeddings", 3);
    expect_int("SELECT count(*) FROM memory_embeddings_rowids WHERE id='b'", 0);
    expect_text("PRAGMA integrity_check", "ok");

    if (sqlite3_close(db) != SQLITE_OK) fail("close synthetic DB");
    db = NULL;
    printf("TORI_VEC_STANDALONE_SQLITE_3_50_2_FIXTURE_OK\n");
    return 0;
}
