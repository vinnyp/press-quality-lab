#include "textflag.h"

TEXT censusCheckTrampoline<>(SB),NOSPLIT,$0-0
 JMP pql_sandbox_check(SB)
GLOBL ·censusCheckAddr(SB),RODATA,$8
DATA ·censusCheckAddr(SB)/8,$censusCheckTrampoline<>(SB)

TEXT censusDlsymTrampoline<>(SB),NOSPLIT,$0-0
 JMP pql_census_dlsym(SB)
GLOBL ·censusDlsymAddr(SB),RODATA,$8
DATA ·censusDlsymAddr(SB)/8,$censusDlsymTrampoline<>(SB)

TEXT ·censusNoReportValue(SB),NOSPLIT,$0-12
 MOVD address+0(FP), R0
 MOVW (R0), R0
 MOVW R0, ret+8(FP)
 RET
