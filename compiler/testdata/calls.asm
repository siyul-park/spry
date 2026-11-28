; O0
func __main__.<module>
@b0:
; calls.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0067
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; calls.py:7
0035:	i64.const 0x000000000000000A
0044:	const.get 0x0002
0047:	call
0048:	local.set 0x01
0050:	local.get 0x01
0052:	const.get 0x0003
0055:	call
0056:	const.get 0x0004
0059:	string.concat
0060:	const.get 0x0005
0063:	call
0064:	br L0067
L0067:
0067:	nop

func __main__.fib
.local 0 n
@b0:
; calls.py:2
0000:	local.get 0x00
0002:	ref.test 0x0000
0005:	i32.eqz
0006:	br_if L0139
0009:	local.get 0x00
0011:	ref.cast 0x0000
0014:	i64.const 0x0000000000000002
0023:	i64.lt_s
L0024:
0024:	i32.eqz
0025:	br_if L0031
@b1:
; calls.py:3
0028:	local.get 0x00
0030:	return
@b2:
@b3:
L0031:
; calls.py:4
0031:	local.get 0x00
0033:	ref.test 0x0000
0036:	i32.eqz
0037:	br_if L0158
0040:	local.get 0x00
0042:	ref.cast 0x0000
0045:	i64.const 0x0000000000000001
0054:	i64.sub_ovf_s
0055:	br_if L0157
L0058:
0058:	local.set 0x01
0060:	local.get 0x01
0062:	const.get 0x0002
0065:	call
0066:	local.set 0x01
0068:	local.get 0x00
0070:	ref.test 0x0000
0073:	i32.eqz
0074:	br_if L0177
0077:	local.get 0x00
0079:	ref.cast 0x0000
0082:	i64.const 0x0000000000000002
0091:	i64.sub_ovf_s
0092:	br_if L0176
L0095:
0095:	local.set 0x02
0097:	local.get 0x02
0099:	const.get 0x0002
0102:	call
0103:	local.set 0x02
0105:	local.get 0x01
0107:	ref.test 0x0000
0110:	local.get 0x02
0112:	ref.test 0x0000
0115:	i32.and
0116:	i32.eqz
0117:	br_if L0196
0120:	local.get 0x01
0122:	ref.cast 0x0000
0125:	local.get 0x02
0127:	ref.cast 0x0000
0130:	i64.add_ovf_s
0131:	br_if L0195
L0134:
0134:	local.set 0x02
0136:	local.get 0x02
0138:	return
L0139:
; calls.py:2
0139:	local.get 0x00
0141:	i64.const 0x0000000000000002
0150:	const.get 0x0006
0153:	call
0154:	br L0024
L0157:
; calls.py:4
0157:	drop
L0158:
0158:	local.get 0x00
0160:	i64.const 0x0000000000000001
0169:	const.get 0x0007
0172:	call
0173:	br L0058
L0176:
0176:	drop
L0177:
0177:	local.get 0x00
0179:	i64.const 0x0000000000000002
0188:	const.get 0x0007
0191:	call
0192:	br L0095
L0195:
0195:	drop
L0196:
0196:	local.get 0x01
0198:	local.get 0x02
0200:	const.get 0x0008
0203:	call
0204:	br L0134
; O2
func __main__.<module>
; calls.py:0
0000:	global.get 0x0000
0003:	local.tee 0x00
0005:	const.get 0x0009
0008:	i32.ne
0009:	br_if L0060
0012:	const.get 0x000A
0015:	global.set 0x0000
0018:	const.get 0x0000
0021:	global.set 0x0001
0024:	const.get 0x0001
0027:	global.set 0x0002
; calls.py:7
0030:	i64.const 0x000000000000000A
0039:	const.get 0x0002
0042:	call
0043:	local.tee 0x01
0045:	const.get 0x0003
0048:	call
0049:	const.get 0x0004
0052:	string.concat
0053:	const.get 0x0005
0056:	call
0057:	br L0060
L0060:

func __main__.fib
; calls.py:2
0000:	local.get 0x00
0002:	ref.test 0x0000
0005:	i32.eqz
0006:	br_if L0139
0009:	local.get 0x00
0011:	ref.cast 0x0000
0014:	i64.const 0x0000000000000002
0023:	i64.lt_s
L0024:
0024:	i32.eqz
0025:	br_if L0031
; calls.py:3
0028:	local.get 0x00
0030:	return
L0031:
; calls.py:4
0031:	local.get 0x00
0033:	ref.test 0x0000
0036:	i32.eqz
0037:	br_if L0158
0040:	local.get 0x00
0042:	ref.cast 0x0000
0045:	i64.const 0x0000000000000001
0054:	i64.sub_ovf_s
0055:	br_if L0157
L0058:
0058:	local.set 0x01
0060:	local.get 0x01
0062:	const.get 0x0002
0065:	call
0066:	local.set 0x01
0068:	local.get 0x00
0070:	ref.test 0x0000
0073:	i32.eqz
0074:	br_if L0177
0077:	local.get 0x00
0079:	ref.cast 0x0000
0082:	i64.const 0x0000000000000002
0091:	i64.sub_ovf_s
0092:	br_if L0176
L0095:
0095:	local.set 0x02
0097:	local.get 0x02
0099:	const.get 0x0002
0102:	call
0103:	local.set 0x02
0105:	local.get 0x01
0107:	ref.test 0x0000
0110:	local.get 0x02
0112:	ref.test 0x0000
0115:	i32.and
0116:	i32.eqz
0117:	br_if L0196
0120:	local.get 0x01
0122:	ref.cast 0x0000
0125:	local.get 0x02
0127:	ref.cast 0x0000
0130:	i64.add_ovf_s
0131:	br_if L0195
L0134:
0134:	local.set 0x02
0136:	local.get 0x02
0138:	return
L0139:
; calls.py:2
0139:	local.get 0x00
0141:	i64.const 0x0000000000000002
0150:	const.get 0x0006
0153:	call
0154:	br L0024
L0157:
; calls.py:4
0157:	drop
L0158:
0158:	local.get 0x00
0160:	i64.const 0x0000000000000001
0169:	const.get 0x0007
0172:	call
0173:	br L0058
L0176:
0176:	drop
L0177:
0177:	local.get 0x00
0179:	i64.const 0x0000000000000002
0188:	const.get 0x0007
0191:	call
0192:	br L0095
L0195:
0195:	drop
L0196:
0196:	local.get 0x01
0198:	local.get 0x02
0200:	const.get 0x0008
0203:	call
0204:	br L0134
