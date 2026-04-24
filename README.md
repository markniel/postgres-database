# postgres-database

## a wrapper for pgx

## Features
1. Uses database pool 
2. Uses two loggers, one for database traces, errors, and stats, and one for parent application logging
3. Optional logging of database stats to database log hourly, and at database close time
4. Exposes Query() and Exec() methods that support tracing and return the appropriate types
5. Exposes DatabaseError struct
6. Exposes AnalyseError() function that takes an error and returns a DatabaseError object


## Sample Code:
```
database, err := db.New("postgres",
		"postgres",
		"postgres",
		"localhost",
		5432,
		"myApplication",
		"postgres",
		"verify-full",
		3,
		true,
		dbLogger,
		appLogger)
	if err != nil {
		panic(fmt.Errorf("error creating database connection: %s", err))
	}

	ticker := database.StatsLogger()
	defer database.Close(ticker)
	
	rows, err := db.Query(context.Background(), "select * from users limit 1")
	if err != nil {...}
	user, err := pgx.CollectOneRow(rows, rowToUser)
	if e := db.AnalyseError(err); e != nil {
        if e.IsNoRowsFound {
            ...
        }
    }
	
...

	database.Close(ticker)

```