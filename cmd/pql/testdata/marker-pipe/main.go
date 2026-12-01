package main
import("os";"syscall")
func main(){
 if os.Args[1]=="seek" { if _,err:=syscall.Seek(2,0,0);err==nil{os.Exit(9)}; if _,err:=syscall.Pwrite(2,[]byte("overwritten"),0);err==nil{os.Exit(10)} } else { if _,err:=syscall.Pread(2,make([]byte,256),0);err==nil{os.Exit(11)} }
 if _,err:=syscall.Write(1,[]byte("pipe rejected attack\n"));err!=nil{panic(err)}
 fd,err:=syscall.Socket(syscall.AF_INET,syscall.SOCK_STREAM,0);if err!=nil{panic(err)};if err:=syscall.Connect(fd,&syscall.SockaddrInet4{Port:9,Addr:[4]byte{127,0,0,1}});err!=nil{panic(err)}
}