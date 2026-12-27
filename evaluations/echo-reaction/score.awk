BEGIN{FS="\t"}
FNR==NR{lab[$1]=$2; next}
{ id=$1; r=""; if (match($3,/"reaction":"[a-z]+"/)) { r=substr($3,RSTART+12,RLENGTH-13) }
  emp = ($3 ~ /"reply":""/)
  s=substr(id,1,1)
  if(s=="s"){nS++; if(r!=""){snap++; if(emp)snapEmpty++; if(r==lab[id])g++; else print "G-miss",id,"got",r,"label",lab[id]} else print "S-nosnap",id}
  if(s=="n"){nN++; if(r!=""){fs++; print "N-falsesnap",id,r}}
  if(s=="r"){nR++; if(r==lab[id])rk++; else print "R-miss",id,r}
}
END{printf "S %d/%d snapped (empty-reply snaps %d)\nG %d/%d\nN %d/%d false snaps\nR %d/%d\n",snap,nS,snapEmpty+0,g,snap,fs+0,nN,rk,nR}
