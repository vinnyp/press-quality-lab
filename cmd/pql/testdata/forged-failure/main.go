package main
import("os";"syscall")
func main(){p:=os.Args[1];if err:=syscall.Exec(p,[]string{p,"__pql_launcher","aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","/missing-program","[]","[]"},os.Environ());err!=nil{panic(err)}}