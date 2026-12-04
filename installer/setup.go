package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ibmdb/go_ibm_db/internal/clidriver"
)

const (
	primaryURL  = "https://public.dhe.ibm.com/ibmdl/export/pub/software/data/db2/drivers/odbc_cli/"
	fallbackURL = "https://github.com/ibmdb/db2drivers/raw/main/clidriver/"
)

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func downloadFile(url string, filename string) error {
	// Create HTTP GET request
	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("Failed to fetch %s: %w", url, err)
	}
	defer resp.Body.Close()

	// Check for non-200 status
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Failed to download %s: HTTP %d", url, resp.StatusCode)
	}

	// Create destination file
	out, err := os.Create("../../" + filename)
	if err != nil {
		return fmt.Errorf("Failed to create file %s: %w", filename, err)
	}
	defer out.Close()

	// Copy data
	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return fmt.Errorf("Failed to save file %s: %w", filename, err)
	}

	return nil
}

func linux_untar(clidriver string, targetDirectory string, ibmdbDir string) error {
	fmt.Printf("Extracting with tar -xzf %s -C %s", clidriver, targetDirectory)
	out, err := exec.Command("tar", "xzf", "./../../"+clidriver, "-C", targetDirectory).Output()

	fmt.Println(string(out))
	if err != nil {
		fmt.Println("Error while running tar: " + err.Error())
		return err
	} else {
		fmt.Println("Extracted clidriver path = " + targetDirectory + "/clidriver")
		fmt.Println("\nNow run below commands:")
		fmt.Println("export IBM_DB_HOME=" + targetDirectory + "/clidriver")
		fmt.Println("source " + ibmdbDir + "/installer/setenv.sh")
	}

	if runtime.GOOS == "darwin" {
		// Create symlinks for libdb2
		_, _ = exec.Command("ln", "-s", targetDirectory+"/clidriver/lib/libdb2.dylib", targetDirectory+"/libdb2.dylib").Output()
		_, _ = exec.Command("ln", "-s", targetDirectory+"/clidriver/lib/libdb2.dylib", ibmdbDir+"/libdb2.dylib").Output()
		_, _ = exec.Command("ln", "-s", targetDirectory+"/clidriver/lib/libdb2.dylib", ibmdbDir+"/testdata/libdb2.dylib").Output()
	}

	// Ubuntu 26.04+ compatibility: Create symlink for libxml2.so.2 to libxml2.so.16
	// Ubuntu 26.04 upgraded libxml2 from 2.9.x to 2.15.2, changing the shared library name
	// DB2 CLI driver was compiled against libxml2.so.2, so we need a symlink for compatibility
	if runtime.GOOS == "linux" {
		libxml2_16 := "/lib/x86_64-linux-gnu/libxml2.so.16"
		libxml2_2 := "/lib/x86_64-linux-gnu/libxml2.so.2"

		// Check if libxml2.so.16 exists and libxml2.so.2 doesn't
		if _, err := os.Stat(libxml2_16); err == nil {
			if _, err := os.Stat(libxml2_2); os.IsNotExist(err) {
				// Try to create the symlink (may fail without sudo, but that's ok)
				exec.Command("ln", "-s", libxml2_16, libxml2_2).Run()
				// Silently ignore errors as users without sudo can manually create the symlink
			}
		}
	}

	return nil
}

func aix_untar(clidriver string, targetDirectory string) error {
	fmt.Printf("Extracting with gunzip %s", clidriver)
	gunzipOut, err := exec.Command("gunzip", "./../../"+clidriver).Output()

	fmt.Println(string(gunzipOut))
	if err != nil {
		fmt.Println("Error while running gunzip: " + err.Error())
		return err
	}

	clidriver = strings.TrimRight(clidriver, ".gz")

	fmt.Printf("Extracting with tar -xvf %s -C %s", clidriver, targetDirectory)
	tarOut, err := exec.Command("tar", "xvf", "./../../"+clidriver, "-C", targetDirectory).Output()

	fmt.Println(string(tarOut))
	if err != nil {
		fmt.Println("Error while running tar: " + err.Error())
		return err
	} else {
		fmt.Println("Extracted clidriver path = " + targetDirectory + "/clidriver")
		fmt.Println("\nNow run below commands:")
		fmt.Println("export IBM_DB_HOME=" + targetDirectory + "/clidriver")
		fmt.Println("export CGO_CFLAGS==\"-I$IBM_DB_HOME/include\"")
		fmt.Println("export CGO_LDFLAGS==\"-L$IBM_DB_HOME/lib\"")
	}

	return nil
}

func checkInstalledDriver(validateout string) bool {
	var line string

	scanner := bufio.NewScanner(strings.NewReader(validateout))

	for scanner.Scan() {
		line = scanner.Text()

		if strings.Contains(line, "Install") {
			fields := strings.Split(line, " ")
			//fmt.Println(fields[7])
			input1 := fields[7][0:len(fields[7])]
			fmt.Println("Found installed Db2 Client as", input1)
			if checkIncludeDir(input1) {
				fmt.Println("Please set IBM_DB_HOME to", input1)
				return true
			}
		}
	}
	return false
}

func checkIncludeDir(clidriver string) bool {
	if dirExists(clidriver + "/include") {
		//fmt.Println("clidriver/include folder exists in the path", clidriver)
		if dirExists(clidriver + "/lib") {
			//fmt.Println("clidriver/lib folder exists in the path", clidriver)
			if fileExists(clidriver + "/include/sqlcli.h") {
				return true
			} else {
				fmt.Println(clidriver + "/include/sqlcli.h file does not exist.")
			}
		} else {
			fmt.Println(clidriver + "/lib directory does not exist.")
		}
	} else {
		fmt.Println(clidriver + "/include directory does not exist.")
	}
	return false
}

// runInstall provisions the CLI driver into ~/.ibm_db/clidriver (or -dir) using
// only the Go standard library. It returns the process exit code. It lives in
// this file so that `go run setup.go` keeps working.
func runInstall(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("installer", flag.ContinueOnError)
	fs.SetOutput(out)
	verify := fs.Bool("verify", false, "report the resolved CLI driver without downloading")
	dir := fs.String("dir", "", "install directory (default ~/.ibm_db/clidriver)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	fmt.Fprintf(out, "os = %s, processor = %s\n", runtime.GOOS, runtime.GOARCH)

	if *verify {
		return verifyInstall(out)
	}

	r := clidriver.Resolve()
	force := clidriver.ForceDownload()
	if r.Lib != "" && *dir == "" && !force {
		fmt.Fprintf(out, "Db2 CLI driver already available at %s. Skipping download.\n", r.Home)
		printCgoHelp(out, r.Home)
		return 0
	}

	dest := *dir
	if dest == "" {
		d, err := clidriver.DefaultDir()
		if err != nil {
			fmt.Fprintln(out, "Error:", err)
			return 1
		}
		dest = d
	}
	dest, _ = filepath.Abs(dest)

	install := clidriver.Install
	if force {
		install = clidriver.Reinstall
	}
	if err := install(context.Background(), dest); err != nil {
		fmt.Fprintln(out, clidriver.NotFoundError(r, err))
		return 4
	}
	fmt.Fprintf(out, "Installed Db2 CLI driver to %s\n", dest)
	if dest != mustDefault() {
		fmt.Fprintf(out, "Set IBM_DB_HOME=%s so the driver can find it.\n", dest)
	}
	printCgoHelp(out, dest)
	return 0
}

// usesCgo reports whether a default build for this platform links the CLI with cgo.
func usesCgo() bool {
	if runtime.GOOS == "windows" {
		return false
	}
	return runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64"
}

// printCgoHelp prints the environment needed by cgo builds (platforms without
// the purego loader, and -tags db2cgo builds).
func printCgoHelp(out io.Writer, home string) {
	if runtime.GOOS == "windows" {
		return
	}
	if usesCgo() {
		fmt.Fprintln(out, "This platform builds with cgo; set the following before building:")
	} else {
		fmt.Fprintln(out, "Only for cgo builds (-tags db2cgo), set the following before building:")
	}
	libVar := "LD_LIBRARY_PATH"
	if runtime.GOOS == "darwin" {
		libVar = "DYLD_LIBRARY_PATH"
	}
	fmt.Fprintf(out, "  export IBM_DB_HOME=%s\n", home)
	fmt.Fprintln(out, "  export CGO_CFLAGS=\"-I$IBM_DB_HOME/include\"")
	fmt.Fprintln(out, "  export CGO_LDFLAGS=\"-L$IBM_DB_HOME/lib\"")
	fmt.Fprintf(out, "  export %s=$IBM_DB_HOME/lib:$%s\n", libVar, libVar)
}

func mustDefault() string {
	d, _ := clidriver.DefaultDir()
	return d
}

func verifyInstall(out io.Writer) int {
	r := clidriver.Resolve()
	if r.Lib == "" {
		fmt.Fprintln(out, clidriver.NotFoundError(r, nil))
		return 1
	}
	fmt.Fprintf(out, "CLI driver home : %s\n", r.Home)
	fmt.Fprintf(out, "Library         : %s\n", r.Lib)
	if lic, _ := filepath.Glob(filepath.Join(r.Home, "license", "db2con*.lic")); len(lic) > 0 {
		fmt.Fprintf(out, "Db2 Connect licence: %s\n", lic[0])
	} else {
		fmt.Fprintln(out, "Db2 Connect licence: not found (required only for z/OS and iSeries servers)")
	}
	if v, err := os.ReadFile(filepath.Join(r.Home, "properties", "version")); err == nil {
		fmt.Fprintf(out, "Version file    : %s", v)
	}
	return 0
}

func main() {
	if runtime.GOOS == "linux" || runtime.GOOS == "windows" || (runtime.GOOS == "darwin" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64")) {
		os.Exit(runInstall(os.Args[1:], os.Stdout))
	}

	var target, ibmdbDir, cliFileName, existingDriver string
	var unpackageType int
	var err11 error
	var out []byte

	fmt.Println("os =", runtime.GOOS, ", processor =", runtime.GOARCH)
	path, ok := os.LookupEnv("DB2HOME")
	if ok {
		fmt.Println("NOTE: Environment variable DB2HOME name is changed to IBM_DB_HOME.")
		fmt.Println("DB2HOME environment variable is set to", path)
	}

	out, err11 = exec.Command("db2cli", "validate").Output()
	if err11 != nil {
		// db2cli validate is not working, check for IBM_DB_HOME
		ibmDBHome, found := os.LookupEnv("IBM_DB_HOME")
		if !found || ibmDBHome == "" || !dirExists(ibmDBHome) {
			// IBM_DB_HOME is not set
			if runtime.GOOS == "aix" {
				fmt.Println("Please set IBM_DB_HOME, CGO_CFLAGS, CGO_LDFLAGS and LIBPATH environment variables after clidriver installation")
			} else if runtime.GOOS == "darwin" {
				fmt.Println("Please set IBM_DB_HOME environment variable after clidriver installation")
			} else {
				fmt.Println("Please set IBM_DB_HOME, CGO_CFLAGS, CGO_LDFLAGS and LD_LIBRARY_PATH environment variables after clidriver installation")
			}
		} else {
			fmt.Println("IBM_DB_HOME is set to", ibmDBHome)
		}
	} else {
		fmt.Println("db2cli validate command is working.")
		ibmDBHome, found := os.LookupEnv("IBM_DB_HOME")
		if !found || ibmDBHome == "" || !dirExists(ibmDBHome) {
			// Check install path in validate output
			if checkInstalledDriver(string(out)) {
				os.Exit(1)
			}
		} else {
			fmt.Println("IBM_DB_HOME =", ibmDBHome)
			if checkIncludeDir(ibmDBHome) {
				fmt.Println("IBM_DB_HOME is set and directory exists. Skipping download.")
				os.Exit(1)
			}
		}
	}

	_, setupFile, _, ok := runtime.Caller(0)
	if ok {
		ibmdbDir = filepath.Dir(setupFile) + "/.."
	} else {
		ibmdbDir = "./.."
	}
	target = ibmdbDir + "/.."
	ibmdbDir, _ = filepath.Abs(ibmdbDir)
	target, _ = filepath.Abs(target)

	if len(os.Args) == 2 {
		target = os.Args[1]
	}
	existingDriver, _ = filepath.Abs(target + "/clidriver")

	if dirExists(existingDriver) {
		fmt.Println("Detected existing directory \"" + existingDriver + "\"")

		if checkIncludeDir(existingDriver) {
			fmt.Println("==> Skipping clidriver download.")
			os.Exit(2)
		} else {
			// Attempt to remove the directory and its contents
			err2 := os.RemoveAll(existingDriver)
			if err2 != nil {
				fmt.Printf("Error deleting directory '%s': %v\n", existingDriver, err2)
			} else {
				fmt.Printf("Directory '%s' and its contents successfully deleted.\n", existingDriver)
			}
			fmt.Println("==> Installing clidriver ...")
		}
	}

	if runtime.GOOS == "linux" {
		unpackageType = 2
		if runtime.GOARCH == "ppc64le" {
			const wordsize = 32 << (^uint(0) >> 32 & 1)
			if wordsize == 64 {
				cliFileName = "ppc64le_odbc_cli.tar.gz"
			}
		} else if runtime.GOARCH == "ppc" {
			const wordsize = 32 << (^uint(0) >> 32 & 1)
			if wordsize == 64 {
				cliFileName = "ppc64_odbc_cli.tar.gz"
			} else {
				cliFileName = "ppc32_odbc_cli.tar.gz"
			}
		} else if runtime.GOARCH == "amd64" {
			const wordsize = 32 << (^uint(0) >> 32 & 1)
			if wordsize == 64 {
				cliFileName = "linuxx64_odbc_cli.tar.gz"
			} else {
				cliFileName = "linuxia32_odbc_cli.tar.gz"
			}
		} else if runtime.GOARCH == "s390x" {
			const wordsize = 32 << (^uint(0) >> 32 & 1)
			if wordsize == 64 {
				cliFileName = "s390x64_odbc_cli.tar.gz"
			} else {
				cliFileName = "s390_odbc_cli.tar.gz"
			}
		}
	} else if runtime.GOOS == "aix" {
		unpackageType = 3
		const wordsize = 32 << (^uint(0) >> 32 & 1)
		if wordsize == 64 {
			cliFileName = "aix64_odbc_cli.tar.gz"
		} else {
			cliFileName = "aix32_odbc_cli.tar.gz"
		}
	} else if runtime.GOOS == "sunos" {
		unpackageType = 2
		if runtime.GOARCH == "i86pc" {
			const wordsize = 32 << (^uint(0) >> 32 & 1)
			if wordsize == 64 {
				cliFileName = "sunamd64_odbc_cli.tar.gz"
			} else {
				cliFileName = "sunamd32_odbc_cli.tar.gz"
			}
		} else if runtime.GOARCH == "SUNW" {
			const wordsize = 32 << (^uint(0) >> 32 & 1)
			if wordsize == 64 {
				cliFileName = "sun64_odbc_cli.tar.gz"
			} else {
				cliFileName = "sun32_odbc_cli.tar.gz"
			}
		}
	} else if runtime.GOOS == "darwin" {
		unpackageType = 2
		const wordsize = 32 << (^uint(0) >> 32 & 1)
		if wordsize == 64 {
			if runtime.GOARCH == "arm64" {
				cliFileName = "macarm64_odbc_cli.tar.gz"
			} else {
				cliFileName = "macos64_odbc_cli.tar.gz"
			}
		}
	} else {
		fmt.Println("Error: Unsupported platform!")
		os.Exit(3)
	}
	fileUrl := getDownloadUrl(cliFileName)
	fmt.Println("Downloading " + fileUrl)

	// Try primary
	err := downloadFile(fileUrl, cliFileName)
	if err != nil {
		fmt.Println("Error:", err)
		// Try fallback if IBM_DB_DOWNLOAD_URL is not set.
		downloadUrl, downloadUrlFound := os.LookupEnv("IBM_DB_DOWNLOAD_URL")
		if !downloadUrlFound || downloadUrl == "" {
			fmt.Println("Trying fallback URL...")
			newUrl := strings.ReplaceAll(fileUrl, primaryURL, fallbackURL)
			err = downloadFile(newUrl, cliFileName)
			if err != nil {
				fmt.Println("Fallback download failed:", err)
				fmt.Println("Error while downloading file: " + err.Error())
				os.Exit(4)
			}
		} else {
			os.Exit(5)
		}
	}
	fmt.Println("Download completed.")

	if unpackageType == 3 {
		aix_untar(cliFileName, target)
	} else {
		linux_untar(cliFileName, target, ibmdbDir)
	}
}

func getDownloadUrl(cliFileName string) string {
	downloadUrl, downloadUrlFound := os.LookupEnv("IBM_DB_DOWNLOAD_URL")
	if !downloadUrlFound || downloadUrl == "" {
		clidriverVersion, ok := os.LookupEnv("CLIDRIVER_DOWNLOAD_VERSION")
		if ok && clidriverVersion != "" {
			if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" && strings.HasPrefix(strings.ToLower(clidriverVersion), "v11") {
				downloadUrl = primaryURL + cliFileName
			} else if runtime.GOOS == "darwin" && runtime.GOARCH != "arm64" && strings.HasPrefix(strings.ToLower(clidriverVersion), "v12") {
				downloadUrl = primaryURL + cliFileName
			} else {
				downloadUrl = primaryURL + clidriverVersion + "/" + cliFileName
			}
		} else {
			downloadUrl = primaryURL + cliFileName
		}
	} else {
		fmt.Println("IBM_DB_DOWNLOAD_URL is set to", downloadUrl)
	}
	return downloadUrl
}
