import json, urllib.request, http.cookiejar, datetime, sys
BASE='http://localhost:8080/api/v1'
class S:
  def __init__(s,u,p):
    s.cj=http.cookiejar.CookieJar(); s.op=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(s.cj)); s.ip='10.9.%d.%d'%(len(u)%250,hash(u)%250)
    c,o=s.call('POST','/auth/login',{'username':u,'password':p}); s.code=c; s.me=o
  def call(s,m,p,d=None):
    req=urllib.request.Request(BASE+p,method=m,data=json.dumps(d).encode() if d is not None else None,headers={'X-Requested-With':'alamani-web','Content-Type':'application/json','X-Real-IP':s.ip})
    try: r=s.op.open(req); c=r.status; b=r.read()
    except urllib.error.HTTPError as e: c=e.code; b=e.read()
    try: return c,json.loads(b or b'{}')
    except Exception: return c,{'raw':b[:200].decode('utf8','replace')}
BGD=datetime.timezone(datetime.timedelta(hours=3)); now=datetime.datetime.now(BGD); today=now.strftime('%Y-%m-%d'); month=now.strftime('%Y-%m')
