package main
import("encoding/json";"os")
func main(){if err:=json.NewEncoder(os.Stdout).Encode(os.Args[1:]);err!=nil{panic(err)}}