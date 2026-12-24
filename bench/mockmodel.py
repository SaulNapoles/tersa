# Fake model server for bench/agents.sh, so agents can be tested without an account.
# Turn 1: asks for the command. Then it stores what the agent sends back and says
# "done", also when the result comes later because the command took long:
# Copilot has to be asked for it, and Antigravity sends it in a message.
import json,sys,os,re
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
port,cmd,out=int(sys.argv[1]),sys.argv[2],sys.argv[3]
SHELLS=['exec_command','shell_command','shell','run_shell_command','run_command','bash','Bash']
def log(kind,x):
    with open(out,'a') as f: f.write(json.dumps({'kind':kind,'data':x})+'\n')
def args(name,schema):
    p=(schema or {}).get('properties',{})
    k=next((k for k in('cmd','command','CommandLine') if k in p),'command')
    a={k:cmd}
    if p.get(k,{}).get('type')=='array': a[k]=['bash','-lc',cmd]
    for r in (schema or {}).get('required',[]):
        if r not in a: a[r]={'string':'run it','boolean':False,'number':60000,'integer':60000}.get(p.get(r,{}).get('type'),'x')
    if 'yield_time_ms' in p: a['yield_time_ms']=20000
    return a
class H(BaseHTTPRequestHandler):
    protocol_version='HTTP/1.1'
    def log_message(self,*a): pass
    def sse(self,evs,named=True):
        b=b''
        for e in evs:
            if named and isinstance(e,dict) and 'type' in e: b+=f"event: {e['type']}\n".encode()
            b+=('data: '+(e if isinstance(e,str) else json.dumps(e))+'\n\n').encode()
        self.send_response(200); self.send_header('content-type','text/event-stream'); self.send_header('content-length',str(len(b))); self.end_headers(); self.wfile.write(b)
    def js(self,o,code=200):
        b=json.dumps(o).encode(); self.send_response(code); self.send_header('content-type','application/json'); self.send_header('content-length',str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        log('get',self.path); self.js({'object':'list','data':[{'id':'mock','object':'model'}],'models':[]})
    def do_POST(self):
        raw=self.rfile.read(int(self.headers.get('content-length',0) or 0))
        try: q=json.loads(raw)
        except Exception: q={}
        p=self.path
        if 'responses' in p: self.on_responses(q)
        elif 'chat/completions' in p: self.chat(q)
        elif 'enerateContent' in p: self.gemini(q,p)
        elif 'count_tokens' in p: self.js({'input_tokens':10})
        elif 'messages' in p: self.claude(q)
        else: log('other',p); self.js({})
    def on_responses(self,q):
        tools={t.get('name'):t for t in q.get('tools',[]) if t.get('name')}
        res=[i for i in q.get('input',[]) if isinstance(i,dict) and 'output' in str(i.get('type',''))]
        use={'input_tokens':10,'output_tokens':5,'total_tokens':15}
        if res:
            log('result',res[-1].get('output')); item={'type':'message','role':'assistant','id':'m1','content':[{'type':'output_text','text':'done'}]}
        else:
            n=next((s for s in SHELLS if s in tools),None); log('tools',list(tools))
            if not n: item={'type':'message','role':'assistant','id':'m0','content':[{'type':'output_text','text':'no shell'}]}
            else: item={'type':'function_call','id':'f1','call_id':'c1','name':n,'arguments':json.dumps(args(n,tools[n].get('parameters')))}
        self.sse([{'type':'response.created','response':{'id':'r1'}},{'type':'response.output_item.done','output_index':0,'item':item},{'type':'response.completed','response':{'id':'r1','usage':use}}])
    def chat(self,q):
        tools={t['function']['name']:t['function'] for t in q.get('tools',[]) or []}
        res=[m for m in q.get('messages',[]) if m.get('role')=='tool']
        base={'id':'x','object':'chat.completion.chunk','created':1,'model':'mock'}
        n=next((s for s in SHELLS if s in tools),None)
        last=res[-1].get('content') if res else ''
        last=last if isinstance(last,str) else json.dumps(last)
        if 'still running' in last and 'read_bash' in tools and len(res)<4:
            shell=re.search(r'shellId: (\w+)',last).group(1)
            d={'role':'assistant','tool_calls':[{'index':0,'id':f'c{len(res)+1}','type':'function','function':{'name':'read_bash','arguments':json.dumps({'shellId':shell,'delay':60})}}]}; fr='tool_calls'
        elif res or not n:
            if res: log('result',last)
            d={'role':'assistant','content':'done'}; fr='stop'
        else:
            log('tools',list(tools)); d={'role':'assistant','tool_calls':[{'index':0,'id':'c1','type':'function','function':{'name':n,'arguments':json.dumps(args(n,tools[n].get('parameters')))}}]}; fr='tool_calls'
        use={'prompt_tokens':10,'completion_tokens':5,'total_tokens':15}
        if q.get('stream'):
            self.sse([{**base,'choices':[{'index':0,'delta':d,'finish_reason':None}]},{**base,'choices':[{'index':0,'delta':{},'finish_reason':fr}],'usage':use},'[DONE]'],False)
        else: self.js({**base,'object':'chat.completion','choices':[{'index':0,'message':d,'finish_reason':fr}],'usage':use})
    def claude(self,q):
        tools={t['name']:t for t in q.get('tools',[]) or [] if 'name' in t}
        res=[x for m in q.get('messages',[]) if isinstance(m.get('content'),list) for x in m['content'] if x.get('type')=='tool_result']
        n=next((s for s in SHELLS if s in tools),None)
        if n and not res:
            log('tools',list(tools)); block={'type':'tool_use','id':'toolu_1','name':n,'input':{}}; stop='tool_use'
            delta={'type':'input_json_delta','partial_json':json.dumps({'command':cmd,'description':'run it'})}
        else:
            if res:
                c=res[-1].get('content'); log('result',c if isinstance(c,str) else ''.join(x.get('text','') for x in c or []))
            block={'type':'text','text':''}; stop='end_turn'; delta={'type':'text_delta','text':'done'}
        use={'input_tokens':10,'output_tokens':5}
        msg={'id':'msg_1','type':'message','role':'assistant','model':q.get('model','mock'),'content':[],'stop_reason':None,'stop_sequence':None,'usage':use}
        if q.get('stream'):
            self.sse([{'type':'message_start','message':msg},{'type':'content_block_start','index':0,'content_block':block},{'type':'content_block_delta','index':0,'delta':delta},{'type':'content_block_stop','index':0},{'type':'message_delta','delta':{'stop_reason':stop,'stop_sequence':None},'usage':use},{'type':'message_stop'}])
        else: self.js({**msg,'content':[{'type':'text','text':'done'}],'stop_reason':'end_turn'})
    def gemini(self,q,p):
        fns={}
        for t in q.get('tools',[]) or []:
            for f in t.get('functionDeclarations',[]) or []: fns[f['name']]=f
        res=[x['functionResponse'] for c in q.get('contents',[]) for x in c.get('parts',[]) if 'functionResponse' in x]
        late=[x['text'] for c in q.get('contents',[]) for x in c.get('parts',[]) if 'finished with result' in x.get('text','')]
        n=next((s for s in SHELLS if s in fns),None)
        if res: log('result',late[-1] if late else res[-1].get('response')); part={'text':'done'}
        elif n: log('tools',list(fns)); part={'functionCall':{'name':n,'args':args(n,fns[n].get('parametersJsonSchema') or fns[n].get('parameters'))}}
        else: part={'text':'{}'}
        o={'candidates':[{'content':{'role':'model','parts':[part]},'finishReason':'STOP','index':0}],'usageMetadata':{'promptTokenCount':10,'candidatesTokenCount':5,'totalTokenCount':15},'modelVersion':'mock'}
        self.sse([o],False) if 'stream' in p else self.js(o)
ThreadingHTTPServer(('127.0.0.1',port),H).serve_forever()
