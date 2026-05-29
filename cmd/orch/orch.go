// The program spawn multiple processes and distribute traffic among them.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
)

func main() {
	pid := os.Getpid()
	log.SetPrefix("[" + strconv.Itoa(pid) + "][orch] ")

	nproc := flag.Uint("nproc", 10, "Number of processes to run")
	flag.Parse()

	approach := flag.Arg(0)
	serverPath := ""
	switch approach {
	case "locking":
		serverPath = "./cmd/locking"
	case "no-mitigation":
		serverPath = "./cmd/no-mitigation"
	case "pee":
		serverPath = "./cmd/probabilistic-early-expiration"
	case "er":
		serverPath = "./cmd/external-recomputation/server"

		// Create worker process
		workerPath := "./cmd/external-recomputation/worker"
		serverBin := filepath.Join("./bin", approach+"-worker")
		buildCmd := exec.Command("go", "build", "-o", serverBin, workerPath)
		buildCmd.Stderr = os.Stderr
		buildCmd.Stdout = os.Stdout
		err := buildCmd.Run()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		cmd := exec.Command(serverBin)
		cmd.Env = os.Environ()
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err = cmd.Start()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		defer func() {
			log.Printf("Terminating external recomputation worker %d\n", cmd.Process.Pid)
			cmd.Process.Signal(syscall.SIGTERM)
			cmd.Wait()
			log.Printf("Terminated external recomputation worker %d\n", cmd.Process.Pid)
		}()
		log.Printf("Started external recomputation worker %d\n", cmd.Process.Pid)
	default:
		fmt.Println("unknown approach: " + approach)
		os.Exit(1)
	}

	startPort := 60000
	cmds := make([]*exec.Cmd, *nproc)
	defer func() {
		for _, cmd := range cmds {
			log.Printf("Terminating process %d\n", cmd.Process.Pid)
			cmd.Process.Signal(syscall.SIGTERM)
			cmd.Wait()
			log.Printf("Terminated process %d\n", cmd.Process.Pid)
		}
	}()

	urls := make([]*url.URL, *nproc)

	serverBin := filepath.Join("./bin", approach)
	buildCmd := exec.Command("go", "build", "-o", serverBin, serverPath)
	buildCmd.Stderr = os.Stderr
	buildCmd.Stdout = os.Stdout
	err := buildCmd.Run()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	// Spawn processes
	for i := range *nproc {
		cmd := exec.Command(serverBin)
		port := startPort + int(i)
		cmd.Env = append(os.Environ(), "APP_PORT="+strconv.Itoa(port))
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err := cmd.Start()
		if err != nil {
			break
		}
		cmds[i] = cmd
		urls[i] = &url.URL{
			Scheme: "http",
			Host:   net.JoinHostPort("localhost", strconv.Itoa(port)),
		}
		log.Printf("Started %s process on port %d\n", approach, port)
	}

	log.Println("Started all process(es)")
	sig := make(chan os.Signal, 1)

	go func() {
		// Start reverse proxy
		lb := NewLoadBalancer(urls)
		http.Handle("/", lb)
		addr := ":60100"
		err := http.ListenAndServe(addr, nil)
		if err != nil {
			fmt.Println(err)
			os.Exit(2)
		}
		log.Println("Started reverse proxy server on " + addr)
	}()

	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	<-sig
}
