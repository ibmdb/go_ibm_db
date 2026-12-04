# go_ibm_db

Interface for GoLang to `DB2 for z/OS`, `DB2 for LUW` and `DB2 for i` database servers.

## API Documentation

> For complete list of go_ibm_db APIs and examples please check [APIDocumentation.md](https://github.com/ibmdb/go_ibm_db/blob/master/API_DOCUMENTATION.md)

## Prerequisite

- **Go**: Go 1.22.1 or newer is recommended for the core driver; the optional Bun ORM integration requires Go 1.24 or newer. Latest version tested: **1.27.1**.

- Git should be installed in your system.

- AIX and cgo builds require a C compiler and the Db2 CLI headers. Linux amd64/arm64 and macOS arm64 do not. The published macOS Intel CLI additionally requires GCC runtime libraries.

- For Docker Linux Container(Ex: Amazon Linux2), use below commands:

```
yum install go git tar libpam
```

### Note:

- Environment variable `DB2HOME` is changed to `IBM_DB_HOME`.

- **SQL1598N Error** - It is expected in absence of valid db2connect license. Please click [here](#for-zos-and-iseries-connectivity-and-sql1598n-error) and read instructions about license requirement and how to apply the license.

- go_ibm_db@v0.5.1 is the last version to download v11.5.9 clidriver by default and first version to support MacOS arm64 platform using v12.1.0 clidriver.
- **It is recommended to use clidriver v12.1.2 or later** as it includes support for DigiCert G5 certificates. See [DigiCert G5 Certificate Migration](#digicert-g5-certificate-migration) section for details.
- There is no MacOS Intel Chip clidriver from v12.1.0 onwards.

## How to Install in Windows

On Windows (amd64 and 386) no C compiler or `PATH` / `LIB` / `CGO_*` settings are needed. The driver loads the Db2 CLI DLL (`db2cli64.dll`, or `db2cli.dll` on 32-bit) by absolute path at run time and builds with `CGO_ENABLED=0`. Windows on ARM64 has no published CLI driver; set `IBM_DB_HOME` to an existing one.

```
go get github.com/ibmdb/go_ibm_db
go run .
```

Here `go run .` runs your own application (a `main` package that imports `_ "github.com/ibmdb/go_ibm_db"` and calls `sql.Open("go_ibm_db", dsn)`), for example the code in "How to run sample program" below.

- On the first connection the driver downloads the matching CLI driver (HTTPS only; default archive pinned by version and SHA-256) into `%USERPROFILE%\.ibm_db\clidriver`, and prints a warning to stderr. Use `IBM_DB_AUTO_DOWNLOAD=0` to forbid this in production and provision with the installer instead.
- If `IBM_DB_HOME` is set it must point to a valid CLI driver (a directory containing `bin\db2cli64.dll`); it is used and nothing is downloaded. An invalid value is an error and never falls back to another driver. When `IBM_DB_HOME` is unset, a CLI driver found on `PATH` is also used, but it is still loaded by absolute path.
- To provision ahead of time (CI, air-gapped build stages): `go run github.com/ibmdb/go_ibm_db/installer@latest`. It works from any directory and never writes to the Go module cache.
- To install the standalone installer binary instead, use `go install github.com/ibmdb/go_ibm_db/installer@latest` (or pin it with `@v0.5.5`).
- To check what the driver will use: `go run github.com/ibmdb/go_ibm_db/installer@latest -verify`.
- Example of using an existing CLI driver: `set IBM_DB_HOME=C:\clidriver`.

The environment variables are the same as on Linux:

| Variable | Purpose |
|---|---|
| `IBM_DB_HOME` | Use an existing CLI driver; disables downloading |
| `IBM_DB_AUTO_DOWNLOAD=0` | Never download automatically |
| `IBM_DB_DOWNLOAD_URL` | HTTPS URL of a CLI driver `.zip` archive; HTTPS only |
| `IBM_DB_DOWNLOAD_SHA256` | Required with a custom URL or a non-default version: the archive's SHA-256 |
| `CLIDRIVER_DOWNLOAD_VERSION` | Pin a CLI driver version, e.g. `set CLIDRIVER_DOWNLOAD_VERSION=v12.1.2` |
| `DOWNLOAD_CLIDRIVER=true` | Installer only: download again into `%USERPROFILE%\.ibm_db\clidriver` (or `-dir`), even if a CLI driver exists |

If the DLL cannot be found or loaded, the error lists every searched path and the command to fix it; the next connection attempt retries. `IBM_DB_INSTALLER_URL` and `DB2HOME` are deprecated aliases of `IBM_DB_DOWNLOAD_URL` and `IBM_DB_HOME`. `installer\setenvwin.bat [path]` is an optional helper that sets `IBM_DB_HOME` and adds `bin` to `PATH` for the current prompt (for example to run `db2cli.exe`).

- Note that the `clidriver` or Runtime Client (RTCL) from IBM Fix Central can be used as well; no `include` directory is needed.

## How to Install in Linux

On Linux (amd64 and arm64) no C compiler, `tar` or `CGO_*` / `LD_LIBRARY_PATH` settings are needed. The driver loads the Db2 CLI library at run time and builds with `CGO_ENABLED=0`. Automatic download is available for amd64; on arm64 set `IBM_DB_HOME` to an existing CLI driver.

```
go get github.com/ibmdb/go_ibm_db
go run .
```

Here `go run .` runs your own application (a `main` package that imports `_ "github.com/ibmdb/go_ibm_db"` and calls `sql.Open("go_ibm_db", dsn)`), for example the code in "How to run sample program" below.

- On the first connection the driver downloads the matching CLI driver (HTTPS only; default archive pinned by version and SHA-256) into `~/.ibm_db/clidriver`, and prints a warning to stderr. Use `IBM_DB_AUTO_DOWNLOAD=0` to forbid this in production and provision with the installer instead.
- If `IBM_DB_HOME` is set it must point to a valid CLI driver (a directory containing `lib/libdb2.so`); it is used and nothing is downloaded. An invalid value is an error and never falls back to another driver.
- To provision ahead of time (containers, CI, air-gapped build stages): `go run github.com/ibmdb/go_ibm_db/installer@latest`. It works from any directory and never writes to the Go module cache.
- To check what the driver will use: `go run github.com/ibmdb/go_ibm_db/installer@latest -verify`.

| Variable | Purpose |
|---|---|
| `IBM_DB_HOME` | Use an existing CLI driver; disables downloading |
| `IBM_DB_AUTO_DOWNLOAD=0` | Never download automatically |
| `IBM_DB_DOWNLOAD_URL` | HTTPS URL of a CLI driver archive; HTTPS only |
| `IBM_DB_DOWNLOAD_SHA256` | Required with a custom URL or a non-default version: the archive's SHA-256 |
| `CLIDRIVER_DOWNLOAD_VERSION` | Pin a CLI driver version |
| `DOWNLOAD_CLIDRIVER=true` | Installer only: download again into `~/.ibm_db/clidriver` (or `-dir`), even if a CLI driver exists |

If the library cannot be found or loaded, the error lists every searched path and the command to fix it; the next connection attempt retries, so you can fix the problem without restarting your program. `IBM_DB_INSTALLER_URL` and `DB2HOME` are deprecated aliases of `IBM_DB_DOWNLOAD_URL` and `IBM_DB_HOME`.

Linux on ppc64le and s390x, and builds using `-tags db2cgo`, still use cgo and the manual steps below (GCC, `CGO_CFLAGS`, `CGO_LDFLAGS`, `LD_LIBRARY_PATH`). Their archives can still be downloaded with the installer.

## How to Install in macOS

On Apple Silicon, no C compiler, Xcode command-line tools, `CGO_*` settings or `DYLD_LIBRARY_PATH` are required. The driver builds with `CGO_ENABLED=0` and loads the Db2 CLI library at run time.

```sh
go get github.com/ibmdb/go_ibm_db
go run .
```

`go run .` runs your own application that imports the driver and opens a connection. On first connection, the driver downloads the CLI driver to `~/.ibm_db/clidriver`, unless `IBM_DB_HOME` selects an existing installation. The default macOS, Linux and Windows archives are pinned and SHA-256 verified. To use a custom URL or a different version, set `IBM_DB_DOWNLOAD_SHA256` to the archive's trusted SHA-256 digest. `IBM_DB_AUTO_DOWNLOAD=0` disables downloads.

To provision ahead of time, run `go run github.com/ibmdb/go_ibm_db/installer@latest`; use `-verify` to report the resolved library. See [INSTALL.md](INSTALL.md) for options.

**Intel macOS:** The published v11.5.9 CLI dylib depends on Intel GCC 8 runtime libraries at `/usr/local/lib/gcc/8/`. They are not bundled in the archive, so a clean-machine two-step installation is not currently guaranteed. A compatible CLI installation can be selected with `IBM_DB_HOME`. Intel runtime validation on a native Intel Mac is still required.

## Linux With cgo

- You may install go_ibm_db using either of below commands

```
go install github.com/ibmdb/go_ibm_db/installer@latest
go install github.com/ibmdb/go_ibm_db/installer@v0.5.5
```

Please check https://github.com/ibmdb/go_ibm_db/blob/master/INSTALL.md for detailed installation instructions.

- If you have a clidriver in your system, use below commands

```
Set IBM_DB_HOME to clidriver downloaded path and
set the environment variables
export IBM_DB_HOME=<clidriver path>/clidriver
export PATH=$PATH:$IBM_DB_HOME/bin
export CGO_CFLAGS=-I$IBM_DB_HOME/include
export CGO_LDFLAGS=-L$IBM_DB_HOME/lib
export LD_LIBRARY_PATH=$LD_LIBRARY_PATH:$IBM_DB_HOME/lib
```

- For Docker Linux Container, use below commands:

```
yum install -y gcc git go wget tar xz make gcc-c++
cd /root
curl -OL https://golang.org/dl/go1.24.5.linux-amd64.tar.gz
tar -C /usr/local -xzf go1.24.5.linux-amd64.tar.gz

rm /usr/bin/go
rm /usr/bin/gofmt
cp /usr/local/go/bin/go /usr/bin/
cp /usr/local/go/bin/gofmt /usr/bin/

go install github.com/ibmdb/go_ibm_db/installer@latest
```

## How to Install in z/OS

- You may install go_ibm_db using the below command

```
go install github.com/ibmdb/go_ibm_db/installer@latest
```

### Configure IBM Open Enterprise SDK for Go on z/OS

If Go was installed from the IBM PAX archive, initialize its z/OS runtime environment before building or testing. Use the installation root supplied by your system administrator:

```sh
export GOROOT=/rsusr/go/latest
export PATH=$GOROOT/bin:$PATH
eval "$($GOROOT/go/etc/goz-env)"
```

If `goz-env` is installed in a different directory, use the path returned by:

```sh
find /rsusr/go/latest -name goz-env -type f -print
```

When cgo is enabled, set `COMPILER_PATH` to the directory containing `clang` or `xlclang` before evaluating `goz-env`. It is not required when `CGO_ENABLED=0`.

Verify the installation before continuing:

```sh
go version
go env GOOS GOARCH CGO_ENABLED
```

### Configure ODBC driver on z/OS

> **Note**
> You must have the following environment variables set.
>
> - IBM_DB_HOME
> - STEPLIB
> - DSNAOINI

Please refer to the [ODBC Guide and References](https://www.ibm.com/support/knowledgecenter/SSEPEK/pdf/db2z_12_odbcbook.pdf) cookbook for how to configure your ODBC driver. Specifically, you need to ensure you have:

1. Apply Db2 on z/OS PTF [UI60551](https://www-01.ibm.com/support/docview.wss?uid=swg1PH05953) to pick up new ODBC functionality to support Node.js applications.

2. Binded the ODBC packages. A sample JCL is provided in the `SDSNSAMP` dataset in member `DSNTIJCL`. Customize the JCL with specifics to your system.

3. Set the `IBM_DB_HOME` environment variable to the High Level Qualifier (HLQ) of your Db2 datasets. For example, if your Db2 datasets are located as `DSNC10.SDSNC.H` and `DSNC10.SDSNMACS`, you need to set `IBM_DB_HOME` environment variable to `DSNC10` with the following statement (can be saved in `~/.profile`):

   ```sh
   # Set HLQ to Db2 datasets.
   export IBM_DB_HOME="DSNC10"
   ```

4. Update the `STEPLIB` environment variable to include the Db2 SDSNEXIT, SDSNLOAD and SDSNLOD2 data sets. You can set the `STEPLIB` environment variable with the following statement, after defining `IBM_DB_HOME` to the high level qualifier of your Db2 datasets as instructed above:

   ```sh
   # Assumes IBM_DB_HOME specifies the HLQ of the Db2 datasets.
   export STEPLIB=$STEPLIB:$IBM_DB_HOME.SDSNEXIT:$IBM_DB_HOME.SDSNLOAD:$IBM_DB_HOME.SDSNLOD2
   ```

5. Configured an appropriate _Db2 ODBC initialization file_ that can be read at application time. You can specify the file by using either a DSNAOINI data definition statement or by defining a `DSNAOINI` z/OS UNIX environment variable. For compatibility with ibm_db, the following properties must be set:

   In COMMON section:

   ```
   MULTICONTEXT=2
   CURRENTAPPENSCH=ASCII
   FLOAT=IEEE
   ```

   In SUBSYSTEM section:

   ```
   MVSATTACHTYPE=RRSAF
   ```

   Here is a sample of a complete initialization file:

   ```
   ; This is a comment line...
   ; Example COMMON stanza
   [COMMON]
   MVSDEFAULTSSID=VC1A
   CONNECTTYPE=1
   MULTICONTEXT=2
   CURRENTAPPENSCH=ASCII
   FLOAT=IEEE
   ; Example SUBSYSTEM stanza for VC1A subsystem
   [VC1A]
   MVSATTACHTYPE=RRSAF
   PLANNAME=DSNACLI
   ; Example DATA SOURCE stanza for STLEC1 data source
   [STLEC1]
   AUTOCOMMIT=1
   CURSORHOLD=1
   ```

Here's a simple script you can run setup your ODBC INI file.
The following script exepcts that you have have defined your subsystem in following way:

`export SUBSYSTEM=<SSID>`

This script will setup your inistialization file.

```shell
export DSNAOINI="$HOME/ODBC_${HOSTNAME}_${SUBSYSTEM}_CAF"
touch $DSNAOINI
/bin/cat /dev/null  > "$DSNAOINI"
/bin/chtag -t -c 1047 "$DSNAOINI"
_BPXK_AUTOCVT=ON /bin/cat <<EOF >"$DSNAOINI"
[COMMON]
MVSDEFAULTSSID=$SUBSYSTEM
CURRENTAPPENSCH=UNICODE
FLOAT=IEEE
[$SUBSYSTEM]
MVSATTACHTYPE=CAF
PLANNAME=DSNACLI
[$HOSTNAME$SUBSYSTEM]
AUTOCOMMIT=1
EOF
```

    Reference Chapter 3 in the [ODBC Guide and References](https://www.ibm.com/support/knowledgecenter/SSEPEK/pdf/db2z_12_odbcbook.pdf) for more instructions.

For a data source defined in `DSNAOINI`, use the data source name in the Go connection string. For example, if the file contains a `[RS25QDS2]` stanza:

```sh
export IBM_DB_HOME=DSN.VC10
export STEPLIB=LC1A.SDSNEXIT:DSN.VC10.SDSNLOD2:DSN.VC10.SDSNLOAD
export DSNAOINI=/u/ts4875/odbc.ini
export DB2_TARGET_PLATFORM=ZOS
export DB2_CONNSTR='DSN=RS25QDS2'
```

Use `DSN=...` rather than `DATABASE=...` when selecting an ODBC data source. On z/OS, `DATABASE=...` may be interpreted as a Db2 location name and result in SQLCODE `-950` if that location is not defined.

## <a name="Licenserequirements"></a>For z/OS and iSeries Connectivity and SQL1598N error

- Connection to `Db2 for z/OS` or `Db2 for i`(AS400) Server using `ibm_db` driver from distributed platforms (Linux, Unix, Windows and MacOS) is not free. It requires either client side or server side license.

- Connection to `Db2 for LUW` or `Informix` Server using `ibm_db` driver is free.

- `ibm_db` returns SQL1598N error in absence of a valid db2connect license. SQL1598N error is returned by the Db2 Server to client.
  To suppress this error, Db2 server must be activated with db2connectactivate utility OR a client side db2connect license file must exist.

- Db2connect license can be applied on database server or client side. A **db2connect license of version 11.5** is required for go_ibm_db.

- For MacOS M1/M2/M3 Chip System (ARM64 processor), db2connect license of version **12.1** is required for go_ibm_db.

- For activating server side license, you can purchase either `Db2 Connect Unlimited Edition for System z®` or `Db2 Connect Unlimited Edition for System i®` license from IBM.

- Ask your DBA to run db2connectactivate utility on Server to activate db2connect license.

- If database Server is enabled for db2connect, no need to apply client side db2connect license.

- If Db2 Server is not db2connectactivated to accept unlimited number of client connection, you must need to apply client side db2connect license.

- db2connectactivate utility and client side db2connect license both comes together from IBM in a single zip file.

- Client side db2connect license is a `db2con*.lic` file that must be copied under `clidriver\license` directory.

- If you have a `db2jcc_license_cisuz.jar` file, it will not work for ibm_db. `db2jcc_license_cisuz.jar` is a db2connect license file for Java Driver. For non-Java Driver, client side db2connect license comes as a file name `db2con*.lic`.

- If environment variable `IBM_DB_HOME` or `IBM_DB_INSTALLER_URL` is not set, `ibm_db` automatically downloads [open source driver specific clidriver](https://public.dhe.ibm.com/ibmdl/export/pub/software/data/db2/drivers/odbc_cli/) and save as `github.com/ibmdb/clidriver`. Ignores any other installation.

- If `IBM_DB_HOME` or `IBM_DB_INSTALLER_URL` is set, you need to have same version of db2connect license as installed db2 client. Check db2 client version using `db2level` command to know version of db2connect license required. The license file should get copied under `$IBM_DB_HOME\license` directory.

- If you do not have db2connect license, contact [IBM Customer Support](https://www.ibm.com/mysupport/s/?language=en_US) to buy db2connect license. Find the `db2con*.lic` file in the db2connect license shared by IBM and copy it under `.../github.com/ibmdb/clidriver/license` directory or `$IBM_DB_HOME/license` directory if `IBM_DB_HOME` is set.

- To know more about license and purchasing cost, please contact [IBM Customer Support](https://www.ibm.com/mysupport/s/?language=en_US).

- To know more about server based licensing viz db2connectactivate, follow below links:

* [Activating the license certificate file for Db2 Connect Unlimited Edition](https://www.ibm.com/docs/en/db2/11.5?topic=li-activating-license-certificate-file-db2-connect-unlimited-edition).
* [Unlimited licensing using db2connectactivate utility](https://www.ibm.com/docs/en/db2/11.1?topic=edition-db2connectactivate-server-license-activation-utility).

## How to run sample program

### example1.go:-

```go
package main

import (
	"database/sql"
	"fmt"
	_ "github.com/ibmdb/go_ibm_db"
)

func main() {
	con := "HOSTNAME=host;DATABASE=name;PORT=number;UID=username;PWD=password"
	db, err := sql.Open("go_ibm_db", con)
	if err != nil {
		fmt.Println(err)
	}
	db.Close()
}
```

To run the sample:-

```
    go mod init example1
    go mod tidy
    go run example1.go
```

For complete list of connection parameters please check [this.](https://www.ibm.com/docs/en/db2/11.5?topic=file-data-server-driver-configuration-keywords)

### example2.go:-

```go
package main

import (
	"database/sql"
	"fmt"
	_ "github.com/ibmdb/go_ibm_db"
)

func Create_Con(con string) *sql.DB {
	db, err := sql.Open("go_ibm_db", con)
	if err != nil {
		fmt.Println(err)
		return nil
	}
	return db
}

// Creating a table.

func create(db *sql.DB) error {
	_, err := db.Exec("DROP table SAMPLE")
	if err != nil {
		_, err := db.Exec("create table SAMPLE(ID varchar(20),NAME varchar(20),LOCATION varchar(20),POSITION varchar(20))")
		if err != nil {
			return err
		}
	} else {
		_, err := db.Exec("create table SAMPLE(ID varchar(20),NAME varchar(20),LOCATION varchar(20),POSITION varchar(20))")
		if err != nil {
			return err
		}
	}
	fmt.Println("TABLE CREATED")
	return nil
}

// Inserting row.

func insert(db *sql.DB) error {
	st, err := db.Prepare("Insert into SAMPLE(ID,NAME,LOCATION,POSITION) values('3242','Mike','Hyderabad','Manager')")
	if err != nil {
		return err
	}
	st.Query()
	return nil
}

// This API selects the data from the table and prints it.

func display(db *sql.DB) error {
	st, err := db.Prepare("select * from SAMPLE")
	if err != nil {
		return err
	}
	err = execquery(st)
	if err != nil {
		return err
	}
	return nil
}

func execquery(st *sql.Stmt) error {
	rows, err := st.Query()
	if err != nil {
		return err
	}
	cols, _ := rows.Columns()
	fmt.Printf("%s    %s   %s    %s\n", cols[0], cols[1], cols[2], cols[3])
	fmt.Println("-------------------------------------")
	defer rows.Close()
	for rows.Next() {
		var t, x, m, n string
		err = rows.Scan(&t, &x, &m, &n)
		if err != nil {
			return err
		}
		fmt.Printf("%v  %v   %v   %v\n", t, x, m, n)
	}
	return nil
}

func main() {
	con := "HOSTNAME=host;DATABASE=name;PORT=number;UID=username;PWD=password"
	type Db *sql.DB
	var re Db
	re = Create_Con(con)
	err := create(re)
	if err != nil {
		fmt.Println(err)
	}
	err = insert(re)
	if err != nil {
		fmt.Println(err)
	}
	err = display(re)
	if err != nil {
		fmt.Println(err)
	}
}
```

To run the sample:-

```
    go mod init example2
    go mod tidy
    go run example2.go
```

### example3.go:-(POOLING)

```go
package main

import (
	_ "database/sql"
	"fmt"
	a "github.com/ibmdb/go_ibm_db"
)

func main() {
	// Defining connection string
	// Depending on your connection type
	// you may wish to add: MULTICONTEXT=0
	con := "HOSTNAME=host;PORT=number;DATABASE=name;UID=username;PWD=password"
	pool := a.Pconnect("PoolSize=100")

	// SetConnMaxLifetime will take the value in SECONDS
	db := pool.Open(con, "SetConnMaxLifetime=30")
	st, err := db.Prepare("Insert into SAMPLE values('hi','hi','hi','hi')")
	if err != nil {
		fmt.Println(err)
	}
	st.Query()

	// Here the time out is default.
	db1 := pool.Open(con)
	st1, err := db1.Prepare("Insert into SAMPLE values('hi1','hi1','hi1','hi1')")
	if err != nil {
		fmt.Println(err)
	}
	st1.Query()

	db1.Close()
	db.Close()
	pool.Release()
	fmt.Println("success")
}
```

To run the sample:-

```
    go mod init example3
    go mod tidy
    go run example3.go
```

### example4.go:-(POOLING- Limit on the number of connections)

```go
package main

import (
           "database/sql"
           "fmt"
           "time"
          a "github.com/ibmdb/go_ibm_db"
       )

func ExecQuery(st *sql.Stmt) error {
        res, err := st.Query()
        if err != nil {
             fmt.Println(err)
        }
        cols, _ := res.Columns()

        fmt.Printf("%s    %s   %s     %s\n", cols[0], cols[1], cols[2], cols[3])
        defer res.Close()
        for res.Next() {
                    var t, x, m, n string
                    err = res.Scan(&t, &x, &m, &n)
                    fmt.Printf("%v  %v   %v     %v\n", t, x, m, n)
        }
        return nil
}

func main() {
	con := "HOSTNAME=host;PORT=number;DATABASE=name;UID=username;PWD=password"
        pool := a.Pconnect("PoolSize=5")

        ret := pool.Init(5, con)
        if ret != true {
                fmt.Println("Pool initializtion failed")
        }

        for i:=0; i<20; i++ {
                db1 := pool.Open(con, "SetConnMaxLifetime=10")
                if db1 != nil {
                        st1, err1 := db1.Prepare("select * from VMSAMPLE")
                        if err1 != nil {
                                fmt.Println("err1 : ", err1)
                        }else{
                                go func() {
                                        ExecQuery(st1)
                                        db1.Close()
                                }()
                        }
                }
        }
        time.Sleep(30*time.Second)
        pool.Release()
}
```

To run the sample:-

```
    go mod init example4
    go mod tidy
    go run example4.go
```

# For Running the Tests:

- Connection information must be specified in the environment variables

```
For example, by sourcing the following ENV variables:
export DB2_DATABASE=<Database Name>
export DB2_USER=<Username>
export DB2_PASSWD=<Password>
export DB2_HOSTNAME=<Hostname or IP>
export DB2_PORT=<Database Port>
```

- OR

```
If not using environment variables, update connection information in
go_ibm_db/testdata/config.json file.
```

- Now run go test command (use go test -v command for details)

- To run a particular test case (use "go test sample_test.go main.go", example "go test Arraystring_test.go main.go")

## Optional Bun ORM Integration

Bun ORM support is maintained separately from the core `go_ibm_db` driver. Users who only use `database/sql` do not need to install Bun or the DB2 Bun dialect, and the core driver does not include those dependencies.

Install the optional modules in an application that uses Bun:

```sh
go get github.com/ibmdb/go_ibm_db@latest
go get github.com/ibmdb/go_ibm_db/db2dialect@latest
go get github.com/uptrace/bun@latest
```

Minimal Bun example for a known DB2 for LUW server:

```go
package main

import (
	"context"
	"database/sql"

	_ "github.com/ibmdb/go_ibm_db"
	"github.com/ibmdb/go_ibm_db/db2dialect"
	"github.com/uptrace/bun"
)

func main() {
	sqlDB, err := sql.Open("go_ibm_db", "DATABASE=testdb;HOSTNAME=localhost;PORT=50000;UID=db2inst1;PWD=password")
	if err != nil {
		panic(err)
	}
	defer sqlDB.Close()

	// Explicit selection avoids the automatic SQLGetInfo platform lookup.
	db := bun.NewDB(sqlDB, db2dialect.NewLUW())
	defer db.Close()

	var count int
	if err := db.NewSelect().ColumnExpr("COUNT(*)").Table("users").Scan(context.Background(), &count); err != nil {
		panic(err)
	}
}
```

Use `db2dialect.NewZOS()` for DB2 for z/OS or `db2dialect.NewIBMi()` for DB2 for IBM i. When the server platform is unknown, call `Init` on `db2dialect.New()` after opening the SQL connection and before passing the dialect to Bun; this detects the target with `SQLGetInfo(SQL_DBMS_NAME)`.

For the complete Bun integration guide, including type mappings and pagination, see [BUN_INTEGRATION.md](BUN_INTEGRATION.md).

## Running Bun ORM Tests

The Bun tests are in the separate `db2dialect/integration` module. Configure the connection information for the target DB2 server and set `DB2_TARGET_PLATFORM` to `LUW`, `ZOS`, or `IBMI` before running them.

From PowerShell:

```powershell
$env:DB2_TARGET_PLATFORM = "LUW" # or ZOS or IBMI
$env:DB2_CONNSTR = "DATABASE=...;HOSTNAME=...;PORT=...;UID=...;PWD=..."
cd db2dialect/integration
go test -v -run "TestBun"
```

On z/OS, if dependency download fails with a reset from `proxy.golang.org`, fetch modules directly from their source repository or use your site-local Go proxy before running the tests:

```bash
cd db2dialect/integration
go env -w GOPROXY=direct
go mod download
go test -v -run "TestBun"
```

If the z/OS host has restricted outbound network access, run `go mod vendor` for this module on a connected host and copy the workspace to z/OS, then run `go test -mod=vendor -v -run "TestBun"`.

# For Secure Database Connection using SSL/TSL

> go_ibm_db supports secure connection to Database Server over SSL same as ODBC/CLI driver. If you have SSL Certificate from server or an CA signed certificate, just use it in connection string as below:

```
connStr := "DATABASE=database;HOSTNAME=hostname;PORT=port;Security=SSL;SSLServerCertificate=<cert.arm_file_path>;PROTOCOL=TCPIP;UID=username;PWD=passwd;";
```

> Note the two extra keywords **Security** and **SSLServerCertificate** used in connection string. `SSLServerCertificate` should point to the SSL Certificate from server or an CA signed certificate. Also, `PORT` must be `SSL` port and not the TCPI/IP port. Make sure Db2 server is configured to accept connection on SSL port else `go_ibm_db` will throw SQL30081N error.

> Value of `SSLServerCertificate` keyword must be full path of a certificate file generated for client authentication.
> It normally has `*.arm` or `*.cert` or `*.pem` extension. `ibm_db` do not support `*.jks` format file as it is not a
> certificate file but a Java KeyStore file, extract certificate from it using keytool and then use the cert file.

> `go_ibm_db` uses IBM ODBC/CLI Driver for connectivity and it do not support a `*.jks` file as keystoredb as `keystore.jks` is meant for Java applications.
> Note that `*.jks` file is a `Java Key Store` file and it is not an SSL Certificate file. You can extract SSL certificate from JKS file using below `keytool` command:

```
keytool -exportcert -alias your_certificate_alias -file client_cert.cert -keystore  keystore.jks
```

Now, you can use the generated `client_cert.cert` as the value of `SSLServerCertificate` in connection string.

> `go_ibm_db` supports only ODBC/CLI Driver keywords in connection string: https://www.ibm.com/docs/en/db2/11.5?topic=odbc-cliodbc-configuration-keywords

> Do not use keyworkds like `sslConnection=true` in connection string as it is a JDBC connection keyword and go_ibm_db
> ignores it. Corresponding ibm_db connection keyword for `sslConnection` is `Security` hence, use `Security=SSL;` in
> connection string instead.

- To connect to dashDB in IBM Cloud, use below connection string:

```
connStr = "DATABASE=database;HOSTNAME=hostname;PORT=port;PROTOCOL=TCPIP;UID=username;PWD=passwd;Security=SSL"
```

> We just need to add **Security=SSL** in connection string to have a secure connection against Db2 server in IBM Cloud.

## <a name="digicert-g5-certificate-migration"></a>DigiCert G5 Certificate Migration

IBM has migrated Db2 SSL certificates from DigiCert G1 to DigiCert G5. If you encounter `SQL30081N` errors related to `sqlccSSLSocketSetup` with protocol specific error code `414` when connecting over SSL to BLUDB, it is likely due to this certificate change.

**Recommended actions:**

1. **Upgrade to clidriver v12.1.2 or later** - This version includes built-in support for DigiCert G5 certificates. Download from: https://public.dhe.ibm.com/ibmdl/export/pub/software/data/db2/drivers/odbc_cli/v12.1.2/

2. **Use the G5 certificate explicitly** - Download the latest DigiCert G5 root certificate (PEM format) from [DigiCert](https://www.digicert.com/kb/digicert-root-certificates.htm) and pass it via the `SSLServerCertificate` connection string keyword:

```
connStr := "DATABASE=database;HOSTNAME=hostname;PORT=port;Security=SSL;SSLServerCertificate=<path_to_g5_cert.pem>;PROTOCOL=TCPIP;UID=username;PWD=passwd;"
```

3. As a temporary workaround, you can add `SSLClientHostnameValidation=OFF;` to the connection string, but this is **not recommended for production** as it disables hostname validation.

For more details, see [Preparing for DigiCert G5 Certificate Migration](https://www.ibm.com/support/pages/preparing-digicert-g5-certificate-migration).

**Note:** You can also create a KeyStore DB using GSKit command line tool and use it in connection string along with other keywords as documented in [DB2 Infocenter](http://www.ibm.com/support/knowledgecenter/en/SSEPGG_11.5.0/com.ibm.db2.luw.admin.sec.doc/doc/t0053518.html).

If you have created a KeyStore DB using GSKit using password or you have got _.kdb file with _.sth file, use
connection string in below format:

```
connStr = "DATABASE=database;HOSTNAME=hostname;PORT=port;PROTOCOL=TCPIP;UID=dbuser;PWD=db2pwd;" +
          "Security=SSL;SslClientKeystoredb=C:/client.kdb;SSLClientKeystash=C:/client.sth;"
OR,
connStr = "DATABASE=database;HOSTNAME=hostname;PORT=port;PROTOCOL=TCPIP;UID=dbuser;PWD=db2pwd;" +
          "Security=SSL;SslClientKeystoredb=C:/client.kdb;SSLClientKeystoreDBPassword=kdbpasswd;"
```

> If you have downloaded `IBMCertTrustStore` from IBM site, ibm*db will not work with it; you need to
> download `Secure Connection Certificates.zip` file that comes for IBM DB2 Command line tool(CLP).
> `Secure Connection Certificates.zip` has *.kdb and \_.sth files that should be used as the value of
> `SSLClientKeystoreDB` and `SSLClientKeystash` in connection string.

# Logging:

- You may enable logging in the go_ibm_db module to trace activities. Logging can be directed to be console or a specified file.

```
# Log on console:
export GO_IBMDB_TRACE=stdout
go run sample.go

# Log to a file (e.g., log.txt)
export GO_IBMDB_TRACE=log.txt
go run sample.go

```
For complete Bun ORM integration with IBM DB2, including examples, type mappings, and advanced features, please refer to the [Bun ORM Integration Guide](BUN_INTEGRATION.md).
