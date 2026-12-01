package main
import("fmt";"syscall")
func main(){_,_,e:=syscall.Syscall(syscall.SYS_FCNTL,3,syscall.F_GETFD,0);fmt.Printf("fd3_closed=%t\n",e==syscall.EBADF)}