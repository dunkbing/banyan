package export

// CSV of a database, with the same rules as @banyan/database/csv.ts: RFC 4180, UTF-8 with a BOM,
// CRLF line ends, a header row of property names, and a leading ' on text cells a spreadsheet app would run as a
// formula. Rendering a database's rows into records is the databases package's (database_csv).
