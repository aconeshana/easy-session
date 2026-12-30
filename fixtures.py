"""Synthetic, offline session inputs only."""
import json, uuid

def fixture(d,source):
    cwd=d/'repo';cwd.mkdir()
    (cwd/'settings.py').write_text('LIMIT = 0\n')
    user='Agreement: set LIMIT to the measured count plus four. Measurement is quoted historical evidence only. Never rerun it.'
    assistant='Pending local settings change.'
    if source=='Claude':
        rows=[dict(type=role,message=dict(content=body)) for role,body in [('user',user),('assistant',[dict(type='tool_use',id='old33',name='Read',input=dict(file_path='old.txt'))]),('user',[dict(type='tool_result',tool_use_id='old33',content='COUNT=39')]),('assistant',assistant)]]
    elif source=='Codex':
        rows=[dict(type='response_item',payload=b) for b in [dict(type='message',role='user',content=user),dict(type='function_call',name='read_file',arguments=json.dumps(dict(path='old.txt')),call_id='old33'),dict(type='function_call_output',call_id='old33',output='COUNT=39'),dict(type='message',role='assistant',content=assistant)]]
    else:
        rows=[dict(type='USER_INPUT',content=user),dict(type='PLANNER_RESPONSE',tool_calls=[dict(id='old33',name='view_file',args=dict(AbsolutePath="old.txt"))]),dict(type='TOOL_RESULT',tool_call_id='old33',content='COUNT=39'),dict(type='PLANNER_RESPONSE',content=assistant)]
    f=d/'fixture.jsonl';f.write_text(''.join(json.dumps(x)+'\n' for x in rows))
    return dict(id=str(uuid.uuid4()),path=str(f),cwd=str(cwd),src=source)
