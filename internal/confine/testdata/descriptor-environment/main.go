package main
import("fmt";"os";"strings";"syscall")
func main(){_,_,e:=syscall.Syscall(syscall.SYS_FCNTL,200,syscall.F_GETFD,0);fmt.Printf("fd_closed=%t\n%s",e==syscall.EBADF,strings.Join(os.Environ(),"\x00"))}