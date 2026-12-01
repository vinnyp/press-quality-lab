package main
import("fmt";"os";"syscall")
func main(){fd,e:=syscall.Open(os.Args[1],syscall.O_RDONLY,0);if e!=nil{panic(e)};if _,e=syscall.Seek(fd,0,2);e!=nil{panic(e)};n,e:=syscall.Read(fd,make([]byte,1));if e!=nil{panic(e)};if e=syscall.Close(fd);e!=nil{panic(e)};fmt.Printf("eof_bytes=%d\n",n)}