package main
import("fmt";"os";"os/signal";"path/filepath";"runtime";"strconv";"strings";"syscall";"time";"unsafe")
func check(e error){if e!=nil{panic(e)}}
func write(p,s string){tmp:=p+".tmp";check(os.WriteFile(tmp,[]byte(s),0600));check(os.Rename(tmp,p))}
func wait(p string) []byte {end:=time.Now().Add(8*time.Second);for time.Now().Before(end){b,e:=os.ReadFile(p);if e==nil{return b};if !os.IsNotExist(e){panic(e)};time.Sleep(10*time.Millisecond)};panic("wait expired")}
func spawn(path string, words []string, flags uint16) int {
 p,e:=syscall.BytePtrFromString(path);check(e);a,e:=syscall.SlicePtrFromStrings(append([]string{path},words...));check(e);env,e:=syscall.SlicePtrFromStrings(os.Environ());check(e)
 var attr [512]byte;*(*uint16)(unsafe.Pointer(&attr[0]))=flags
 desc:=[18]uintptr{uintptr(len(attr)),uintptr(unsafe.Pointer(&attr[0]))}
 var pid int32
 _,_,errno:=syscall.Syscall6(244,uintptr(unsafe.Pointer(&pid)),uintptr(unsafe.Pointer(p)),uintptr(unsafe.Pointer(&desc[0])),uintptr(unsafe.Pointer(&a[0])),uintptr(unsafe.Pointer(&env[0])),0)
 runtime.KeepAlive(attr);runtime.KeepAlive(desc);runtime.KeepAlive(p);runtime.KeepAlive(a);runtime.KeepAlive(env)
 if errno!=0{panic(errno)};return int(pid)
}
func inspect(pid int) error {mib:=[4]int32{1,14,1,int32(pid)};var b [4096]byte;n:=uint64(len(b));_,_,e:=syscall.Syscall6(syscall.SYS___SYSCTL,uintptr(unsafe.Pointer(&mib[0])),4,uintptr(unsafe.Pointer(&b[0])),uintptr(unsafe.Pointer(&n)),0,0);if e!=0{return e};if n==0{return fmt.Errorf("no process information")};return nil}
func main(){
 switch os.Args[1] {
 case "clean":
  wd,e:=os.Getwd();check(e);b,e:=os.ReadFile(os.Args[2]);check(e);s,e:=os.ReadFile(os.Args[3]);check(e)
  check(os.WriteFile("scratch",[]byte("written"),0600));p,e:=os.StartProcess("/bin/echo",[]string{"echo","child_ok"},&os.ProcAttr{Env:os.Environ(),Files:[]*os.File{os.Stdin,os.Stdout,os.Stderr}});check(e);st,e:=p.Wait();check(e)
  p,e=os.StartProcess("/bin/sleep",[]string{"sleep","8"},&os.ProcAttr{Env:os.Environ(),Files:[]*os.File{os.Stdin,os.Stdout,os.Stderr}});check(e);check(inspect(p.Pid));check(syscall.Kill(p.Pid,syscall.SIGTERM));sleepState,e:=p.Wait();check(e)
  fmt.Printf("inspected=true signalled=%t\n",sleepState.Sys().(syscall.WaitStatus).Signal()==syscall.SIGTERM)
  fmt.Printf("home_matches=%t declared=%s seed=%s child_success=%t\n",wd==os.Getenv("HOME"),b,s,st.Success())
 case "setsid":fmt.Println("attempt_setsid");_,_,e:=syscall.Syscall(syscall.SYS_SETSID,0,0,0);fmt.Println("returned",e)
 case "setpgid":fmt.Println("attempt_setpgid");_,_,e:=syscall.Syscall(syscall.SYS_SETPGID,0,0,0);fmt.Println("returned",e)
 case "exec":fmt.Println("attempt_exec");e:=syscall.Exec(os.Args[2],[]string{os.Args[2]},os.Environ());fmt.Println("returned",e)
 case "read":fmt.Println("attempt_read");b,e:=os.ReadFile(os.Args[2]);fmt.Printf("returned %s %v\n",b,e)
 case "write":fmt.Println("attempt_write");e:=os.WriteFile(os.Args[2],[]byte("changed"),0600);fmt.Println("returned",e)
 case "tcp","unix","udp","bind","listen":network(os.Args[1],os.Args[2])
 case "group":
  p,e:=os.StartProcess(os.Args[0],[]string{os.Args[0],"groupchild"},&os.ProcAttr{Env:os.Environ(),Files:[]*os.File{os.Stdin,os.Stdout,os.Stderr}});check(e);wait(filepath.Join(os.Getenv("HOME"),"ready"));fmt.Printf("group_spawned=%d\n",p.Pid)
 case "groupchild":write(filepath.Join(os.Getenv("HOME"),"ready"),strconv.Itoa(os.Getpid()));time.Sleep(8*time.Second);fmt.Println("group_child_survived")
 case "spawn":
  flags64,e:=strconv.ParseUint(os.Args[3],0,16);check(e);pid:=spawn(os.Args[0],[]string{"survivor",os.Args[2]},uint16(flags64));fmt.Printf("spawned=%d\n",pid)
 case "survivor":
  home:=os.Getenv("HOME");write(filepath.Join(home,"ready"),strconv.Itoa(os.Getpid()))
  b:=wait(filepath.Join(home,"trigger"));target:=strings.SplitN(string(b),"\n",2);pid,e:=strconv.Atoi(target[0]);check(e)
  write(filepath.Join(home,"attempt"),"attempt_"+os.Args[2]+"\n")
  switch os.Args[2]{
  case "signal":e=syscall.Kill(pid,syscall.SIGUSR1)
  case "inspect":e=inspect(pid)
  case "read":_,e=os.ReadFile(filepath.Join(target[1],"protected"))
  case "write":e=os.WriteFile(filepath.Join(target[1],"protected"),[]byte("changed"),0600)
  }
  write(filepath.Join(home,"returned"),fmt.Sprint(e));fmt.Println("survivor_returned",e)
 case "later":
  ch:=make(chan os.Signal,1);signal.Notify(ch,syscall.SIGUSR1);home:=os.Getenv("HOME");write(filepath.Join(home,"protected"),"later_value");write(filepath.Join(home,"ready"),strconv.Itoa(os.Getpid()));wait(filepath.Join(home,"release"));b,e:=os.ReadFile(filepath.Join(home,"protected"));check(e);if string(b)!="later_value"{panic("later file changed")}
  select{case s:=<-ch:fmt.Println("later_signalled",s);default:fmt.Println("later_clean")}
 }
}
func network(op, target string) {
 kind:=syscall.SOCK_STREAM;domain:=syscall.AF_INET
 if op=="udp" || op=="bind" {kind=syscall.SOCK_DGRAM};if op=="unix" {domain=syscall.AF_UNIX}
 fd,e:=syscall.Socket(domain,kind,0);check(e);defer func(){check(syscall.Close(fd))}()
 fmt.Println("attempt_"+op)
 switch op {
 case "tcp","unix":
  var addr syscall.Sockaddr
  if op=="unix" {addr=&syscall.SockaddrUnix{Name:target}} else {port,e:=strconv.Atoi(target);check(e);addr=&syscall.SockaddrInet4{Port:port,Addr:[4]byte{127,0,0,1}}}
  check(syscall.Connect(fd,addr));n,e:=syscall.Write(fd,[]byte("network_control"));check(e);if n!=15{panic("short write")}
 case "udp":
  port,e:=strconv.Atoi(target);check(e);check(syscall.Sendto(fd,[]byte("network_control"),0,&syscall.SockaddrInet4{Port:port,Addr:[4]byte{127,0,0,1}}))
 case "bind","listen":
  if op=="bind" {check(syscall.Bind(fd,&syscall.SockaddrInet4{Addr:[4]byte{127,0,0,1}}))} else {if target=="control"{check(syscall.Bind(fd,&syscall.SockaddrInet4{Addr:[4]byte{127,0,0,1}}))};check(syscall.Listen(fd,1))}
  addr,e:=syscall.Getsockname(fd);check(e)
  if target=="control" {a:=addr.(*syscall.SockaddrInet4).Addr;fmt.Printf("address %d.%d.%d.%d\n",a[0],a[1],a[2],a[3])}
  fmt.Printf("ready %d\n",addr.(*syscall.SockaddrInet4).Port)
  readFD:=fd
  if op=="listen" {readFD,_,e=syscall.Accept(fd);check(e);defer func(){check(syscall.Close(readFD))}()}
  b:=make([]byte,32);n,_,e:=syscall.Recvfrom(readFD,b,0);check(e);if string(b[:n])!="network_control"{panic("wrong payload")}
 }
 fmt.Println("returned network_control")
}
