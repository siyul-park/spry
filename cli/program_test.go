package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/cli"
)

func TestCommand(t *testing.T) {
	root := units(cli.Command())
	for _, tt := range []struct {
		args   []string
		stdout string
	}{
		{[]string{"-c", "print(1)"}, "1\n"},
		{[]string{"-cprint(1)"}, "1\n"},
		{[]string{"-c", "pass", "a", "-z"}, ""},
	} {
		code, stdout, stderr := run(t, root, tt.args...)
		require.Equal(t, cli.ExitOK, code, tt.args)
		require.Empty(t, stderr)
		require.Equal(t, tt.stdout, stdout)
	}
	code, stdout, stderr := run(t, root, "-c", "x = (")
	require.Equal(t, cli.ExitFailure, code)
	require.Empty(t, stdout)
	require.Equal(t, "  File \"<string>\", line 1\n    x = (\n        ^\nSyntaxError: '(' was never closed\n", stderr)
	code, _, stderr = run(t, root, "-c")
	require.Equal(t, cli.ExitUsage, code)
	require.True(t, strings.HasPrefix(stderr, "Argument expected for the -c option\n"))
}

func TestFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ok.py"), []byte("pass\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bad.py"), []byte("x = (\n"), 0o644))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "pkg"), 0o755))
	unreadable := filepath.Join(dir, "unreadable.py")
	require.NoError(t, os.WriteFile(unreadable, []byte("pass\n"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(unreadable, 0o644) })
	locked := filepath.Join(dir, "locked")
	require.NoError(t, os.Mkdir(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	tests := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"exists", []string{"ok.py"}, cli.ExitOK, ""},
		{"absolute", []string{filepath.Join(dir, "ok.py")}, cli.ExitOK, ""},
		{"arguments are not options", []string{"ok.py", "-z", "a"}, cli.ExitOK, ""},
		{"syntax error", []string{"bad.py"}, cli.ExitFailure, "  File \"" + filepath.Join(dir, "bad.py") + "\", line 1\n    x = (\n        ^\nSyntaxError: '(' was never closed\n"},
		{"missing", []string{"no.py"}, cli.ExitUsage, "spry: can't open file '" + filepath.Join(dir, "no.py") + "': [Errno 2] No such file or directory\n"},
		{"directory", []string{"pkg"}, cli.ExitFailure, "spry: can't find '__main__' module in '" + filepath.Join(dir, "pkg") + "'\n"},
		{"not a directory", []string{"ok.py/x"}, cli.ExitUsage, "spry: can't open file '" + filepath.Join(dir, "ok.py", "x") + "': [Errno 20] Not a directory\n"},
		{"trailing separator on a file", []string{"ok.py/"}, cli.ExitUsage, "spry: can't open file '" + dir + string(filepath.Separator) + "ok.py/': [Errno 20] Not a directory\n"},
		{"unreadable file", []string{"unreadable.py"}, cli.ExitUsage, "spry: can't open file '" + unreadable + "': [Errno 13] Permission denied\n"},
		{"permission", []string{"locked/x.py"}, cli.ExitUsage, "spry: can't open file '" + filepath.Join(locked, "x.py") + "': [Errno 13] Permission denied\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if (tt.name == "permission" || tt.name == "unreadable file") && os.Geteuid() == 0 {
				t.Skip("root ignores directory permissions")
			}
			var stdout, stderr bytes.Buffer
			code := cli.New(cli.File()).Run(context.Background(), cli.Process{Args: tt.args, Stdout: &stdout, Stderr: &stderr, Dir: dir})
			require.Equal(t, tt.code, code)
			require.Empty(t, stdout.String())
			require.Equal(t, tt.stderr, stderr.String())
		})
	}

	t.Run("defaults to the current directory", func(t *testing.T) {
		cwd, err := os.Getwd()
		require.NoError(t, err)
		var stderr bytes.Buffer
		code := cli.New(cli.File()).Run(context.Background(), cli.Process{Args: []string{"no-such-script.py"}, Stderr: &stderr})
		require.Equal(t, cli.ExitUsage, code)
		require.Equal(t, "spry: can't open file '"+filepath.Join(cwd, "no-such-script.py")+"': [Errno 2] No such file or directory\n", stderr.String())
	})
}

func TestStdin(t *testing.T) {
	root := units(cli.Stdin())
	var stdout, stderr bytes.Buffer
	code := cli.New(cli.Stdin()).Run(context.Background(), cli.Process{Stdin: strings.NewReader("x = (\n"), Stdout: &stdout, Stderr: &stderr})
	require.Equal(t, cli.ExitFailure, code)
	require.Empty(t, stdout.String())
	require.Equal(t, "  File \"<stdin>\", line 1\n    x = (\n        ^\nSyntaxError: '(' was never closed\n", stderr.String())

	for _, args := range [][]string{nil, {"-"}, {"-", "a"}, {"--"}} {
		code, _, stderr := run(t, root, args...)
		require.Equal(t, cli.ExitOK, code, args)
		require.Empty(t, stderr)
	}
	code, _, text := run(t, root, "x.py")
	require.Equal(t, cli.ExitFailure, code)
	require.Equal(t, "spry: no command selected\n", text)
}

func TestExecute(t *testing.T) {
	t.Run("prints to stdout", func(t *testing.T) {
		code, stdout, stderr := exec(t, "", "-c", "print(1 + 2, 'x')")
		require.Equal(t, cli.ExitOK, code)
		require.Equal(t, "3 x\n", stdout)
		require.Empty(t, stderr)
	})
	t.Run("stdin program", func(t *testing.T) {
		for _, args := range [][]string{nil, {"-"}} {
			code, stdout, _ := exec(t, "print(7)\n", args...)
			require.Equal(t, cli.ExitOK, code)
			require.Equal(t, "7\n", stdout)
		}
	})
	t.Run("an uncaught exception prints its traceback and exits 1", func(t *testing.T) {
		code, stdout, stderr := exec(t, "", "-c", "print(1)\nprint(1 // 0)")
		require.Equal(t, cli.ExitFailure, code)
		require.Equal(t, "1\n", stdout)
		require.Equal(t, "Traceback (most recent call last):\n  File \"<string>\", line 2, in <module>\nZeroDivisionError: division by zero\n", stderr)
	})
	t.Run("a script exception shows its source line", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "boom.py")
		require.NoError(t, os.WriteFile(path, []byte("x = 0\nprint(1 // x)\n"), 0o644))
		var stderr bytes.Buffer
		code := cli.Run(context.Background(), cli.Process{Args: []string{"boom.py"}, Stderr: &stderr, Dir: dir})
		require.Equal(t, cli.ExitFailure, code)
		require.Contains(t, stderr.String(), "File \""+path+"\", line 2, in <module>\n    print(1 // x)\n")
		require.True(t, strings.HasSuffix(stderr.String(), "ZeroDivisionError: division by zero\n"))
	})
	t.Run("an unsupported construct is a GEN diagnostic", func(t *testing.T) {
		code, stdout, stderr := exec(t, "", "-c", "x = {(1, 2): 3}")
		require.Equal(t, cli.ExitFailure, code)
		require.Empty(t, stdout)
		require.True(t, strings.HasPrefix(stderr, "<string>: error GEN: "), stderr)
		require.NotContains(t, stderr, "compiler:")
	})
	t.Run("spry.opt", func(t *testing.T) {
		for _, level := range []string{"0", "1", "2", "3"} {
			code, stdout, stderr := exec(t, "", "-X", "spry.opt="+level, "-c", "print(6 * 7)")
			require.Equal(t, cli.ExitOK, code, stderr)
			require.Equal(t, "42\n", stdout, level)
		}
	})
	t.Run("spry.jit sets the JIT threshold", func(t *testing.T) {
		for _, n := range []string{"-1", "0", "1"} {
			code, stdout, stderr := exec(t, "", "-X", "spry.jit="+n, "-c", "print(6 * 7)")
			require.Equal(t, cli.ExitOK, code, stderr)
			require.Equal(t, "42\n", stdout, n)
		}
		code, _, stderr := exec(t, "", "-X", "spry.jit=fast", "-c", "print(1)")
		require.Equal(t, cli.ExitUsage, code, stderr)
	})
	t.Run("spry.opt runs the SSA optimizer: level 0 keeps int words, level 1 narrows a range loop", func(t *testing.T) {
		const src = "def f():\n    x = 0\n    for i in range(10):\n        x = i * 2\n    return x\n\nprint(f())\n"
		_, _, o0 := exec(t, "", "-X", "spry.opt=0", "-X", "spry.dump=asm", "-X", "spry.dump.exit", "-c", src)
		_, _, o1 := exec(t, "", "-X", "spry.opt=1", "-X", "spry.dump=asm", "-X", "spry.dump.exit", "-c", src)

		require.NotContains(t, o0, "i32.ge_s")
		require.Contains(t, o1, "i32.ge_s")
		for _, level := range []string{"0", "1", "2", "3"} {
			_, stdout, _ := exec(t, "", "-X", "spry.opt="+level, "-c", src)
			require.Equal(t, "18\n", stdout, level)
		}
	})
	t.Run("an invalid spry.opt value is unsupported", func(t *testing.T) {
		code, stdout, _ := exec(t, "", "-X", "spry.opt=9x", "-X", "spry.opt=0", "-c", "print(1)")
		require.Equal(t, cli.ExitUsage, code)
		require.Empty(t, stdout)
	})
	t.Run("spry.dump=asm prints the program and still runs it", func(t *testing.T) {
		code, stdout, stderr := exec(t, "", "-X", "spry.dump=asm", "-c", "print(1)")
		require.Equal(t, cli.ExitOK, code)
		require.Equal(t, "1\n", stdout)
		require.True(t, strings.HasPrefix(stderr, "; func __main__.<module>\n.code\n"), stderr)
		require.Contains(t, stderr, "global.get")
	})
	t.Run("spry.dump=asm with spry.dump.exit does not run", func(t *testing.T) {
		code, stdout, stderr := exec(t, "", "-X", "spry.dump=asm", "-X", "spry.dump.exit", "-c", "print(1)")
		require.Equal(t, cli.ExitOK, code)
		require.Empty(t, stdout)
		require.Contains(t, stderr, "; func __main__.<module>")
	})
	t.Run("spry.opt=0 keeps locals in the asm dump", func(t *testing.T) {
		src := "def f(a: int) -> int:\n    b = a + 1\n    return b\nprint(f(1))\n"
		_, _, o0 := exec(t, "", "-X", "spry.opt=0", "-X", "spry.dump=asm", "-X", "spry.dump.exit", "-c", src)
		_, _, o3 := exec(t, "", "-X", "spry.opt=3", "-X", "spry.dump=asm", "-X", "spry.dump.exit", "-c", src)
		require.NotEqual(t, o0, o3)
	})
}

func TestExecuteArgv(t *testing.T) {
	// sys.argv is not readable by programs yet; the arguments must not change
	// the run.
	code, stdout, _ := exec(t, "", "-c", "print(1)", "a", "b")
	require.Equal(t, cli.ExitOK, code)
	require.Equal(t, "1\n", stdout)
}

// exec runs a command line against the default units with a program on stdin
// and returns the status and both streams.
func exec(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(context.Background(), cli.Process{Args: args, Stdin: strings.NewReader(stdin), Stdout: &stdout, Stderr: &stderr, Dir: t.TempDir()})
	return code, stdout.String(), stderr.String()
}
