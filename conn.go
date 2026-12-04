// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package go_ibm_db

import (
	"context"
	"database/sql/driver"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"github.com/ibmdb/go_ibm_db/api"
	trc "github.com/ibmdb/go_ibm_db/log2"
)

type Conn struct {
	h         api.SQLHDBC
	tx        *Tx
	fetchSize int
}

// parseDSN extracts FETCHSIZE/ROWARRAYSIZE from the connection string and
// returns a cleaned DSN (without those keys) plus the parsed fetch size.
func parseDSN(dsn string) (string, int) {
	fetchSize := 1
	var cleanParts []string
	parts := strings.Split(dsn, ";")
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		kv := strings.SplitN(trimmed, "=", 2)
		if len(kv) == 2 {
			k := strings.TrimSpace(kv[0])
			v := strings.TrimSpace(kv[1])
			if strings.EqualFold(k, "FETCHSIZE") || strings.EqualFold(k, "ROWARRAYSIZE") {
				if size, err := strconv.Atoi(v); err == nil && size > 0 {
					fetchSize = size
				}
				continue
			}
		}
		cleanParts = append(cleanParts, trimmed)
	}
	cleanDSN := strings.Join(cleanParts, ";")
	if len(cleanParts) > 0 {
		cleanDSN += ";"
	}
	return cleanDSN, fetchSize
}

func (d *Driver) Open(dsn string) (driver.Conn, error) {
	return d.open(context.Background(), dsn)
}

func (d *Driver) open(ctx context.Context, dsn string) (driver.Conn, error) {
	trc.Trace1("conn.go: Open() - ENTRY")
	trc.Trace1(fmt.Sprintf("dsn = %s", dsn))

	cleanDSN, fetchSize := parseDSN(dsn)

	if err := d.ensureInit(ctx); err != nil {
		return nil, err
	}

	var out api.SQLHANDLE
	ret := api.SQLAllocHandle(api.SQL_HANDLE_DBC, api.SQLHANDLE(d.h), &out)
	if IsError(ret) {
		return nil, NewError("SQLAllocHandle", d.h)
	}
	h := api.SQLHDBC(out)
	drv.Stats.updateHandleCount(api.SQL_HANDLE_DBC, 1)

	b := api.StringToUTF16(cleanDSN)
	if runtime.GOOS == "zos" {
		ret = api.SQLDriverConnect(h, 0,
			(*api.SQLWCHAR)(unsafe.Pointer(&b[0])), api.SQLSMALLINT(2*len(b)),
			nil, 0, nil, api.SQL_DRIVER_NOPROMPT)
	} else {
		ret = api.SQLDriverConnect(h, 0,
			(*api.SQLWCHAR)(unsafe.Pointer(&b[0])), api.SQLSMALLINT(len(b)),
			nil, 0, nil, api.SQL_DRIVER_NOPROMPT)
	}
	if IsError(ret) {
		defer releaseHandle(h)
		return nil, NewError("SQLDriverConnect", h)
	}
	trc.Trace1("conn.go: Open() - EXIT")
	return &Conn{h: h, fetchSize: fetchSize}, nil
}

// GetInfo reports a string-valued piece of DBMS/driver information via
// SQLGetInfo, for infoType values such as api.SQL_DBMS_NAME, SQL_DBMS_VER,
// SQL_DRIVER_NAME, SQL_DRIVER_VER, SQL_ODBC_VER, SQL_SERVER_NAME,
// SQL_DATABASE_NAME or SQL_USER_NAME. Callers can reach this through
// database/sql's Conn.Raw, since *Conn implements driver.Conn:
//
//	err := db.Conn(ctx).Raw(func(dc interface{}) error {
//	    name, err := dc.(*go_ibm_db.Conn).GetInfo(api.SQL_DBMS_NAME)
//	    ...
//	})
func (c *Conn) GetInfo(infoType uint16) (string, error) {
	trc.Trace1("conn.go: GetInfo() - ENTRY")

	buf := make([]uint16, 128)
	var outLen api.SQLSMALLINT
	// SQLGetInfo expects the buffer size in bytes, not UTF-16 code units,
	// on all platforms, including z/OS.
	ret := api.SQLGetInfo(c.h, api.SQLUSMALLINT(infoType),
		api.SQLPOINTER(unsafe.Pointer(&buf[0])), api.SQLSMALLINT(2*len(buf)), &outLen)
	if IsError(ret) {
		return "", NewError("SQLGetInfo", c.h)
	}

	trc.Trace1("conn.go: GetInfo() - EXIT")
	return api.UTF16ToString(buf), nil
}

func (c *Conn) Close() error {
	trc.Trace1("conn.go: Close() - ENTRY")

	ret := api.SQLDisconnect(c.h)
	if IsError(ret) {
		return NewError("SQLDisconnect", c.h)
	}
	h := c.h
	c.h = api.SQLHDBC(api.SQL_NULL_HDBC)
	trc.Trace1("conn.go: Close() - EXIT")
	return releaseHandle(h)
}

// Query method executes the statement with out prepare if no args provided, and a driver.ErrSkip otherwise (handled by sql.go to execute usual preparedStmt)
func (c *Conn) Query(query string, args []driver.Value) (driver.Rows, error) {
	trc.Trace1("conn.go: Query() - ENTRY")
	trc.Trace1(fmt.Sprintf("query = %s", query))

	if len(args) > 0 {
		// Not implemented for queries with parameters
		return nil, driver.ErrSkip
	}
	var out api.SQLHANDLE
	var os *ODBCStmt
	ret := api.SQLAllocHandle(api.SQL_HANDLE_STMT, api.SQLHANDLE(c.h), &out)
	if IsError(ret) {
		return nil, NewError("SQLAllocHandle", c.h)
	}
	h := api.SQLHSTMT(out)
	drv.Stats.updateHandleCount(api.SQL_HANDLE_STMT, 1)
	b := api.StringToUTF16(query)
	if runtime.GOOS == "zos" {
		// On z/OS, StringToUTF16 does not append null terminator,
		// so we must pass the exact byte length instead of SQL_NTS
		ret = api.SQLExecDirect(h,
			(*api.SQLWCHAR)(unsafe.Pointer(&b[0])), api.SQLINTEGER(2*len(b)))
	} else {
		ret = api.SQLExecDirect(h,
			(*api.SQLWCHAR)(unsafe.Pointer(&b[0])), api.SQL_NTS)
	}
	if IsError(ret) {
		defer releaseHandle(h)
		return nil, NewError("SQLExecDirectW", h)
	}
	ps, err := ExtractParameters(h)
	if err != nil {
		defer releaseHandle(h)
		return nil, err
	}
	os = &ODBCStmt{
		h:          h,
		Parameters: ps,
		usedByRows: true,
		fetchSize:  c.fetchSize,
	}
	err = os.BindColumns()
	if err != nil {
		return nil, err
	}
	trc.Trace1("conn.go: Query() - EXIT")
	return newRows(os), nil
}
