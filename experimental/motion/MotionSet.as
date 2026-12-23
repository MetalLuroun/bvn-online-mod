package {
    import flash.display.*;
    import flash.geom.*;
    import flash.utils.*;
    // An immutable, locally generated map of native positions and two drawing
    // choices. 0 = leave the original artwork alone. Never seek a live clip.
    public final class MotionSet {
        private var data:ByteArray;
        private var forms:Object={};
        private var bound:Dictionary=new Dictionary(true);
        private var scratch:ByteArray=new ByteArray();
        private var cache:Dictionary=new Dictionary(),queue:Array=[];
        private var size:int,epoch:uint;
        private var slots:Vector.<PaintLeaf>=new Vector.<PaintLeaf>();
        private var count:int;
        private static const LIMIT:int=2500000;
        public var missed:uint,detached:uint,relocated:uint;
        public var matched:uint;
        public var motion:uint;
        public var available:int;
        public function MotionSet(atlas:ByteArray){
            // A caller-owned, trusted, local PC62 stream. The caller must not
            // modify or reuse it while the layer is active.
            data=atlas;
            data.position=0;
            data.endian=Endian.BIG_ENDIAN;
            if(data.readUnsignedInt()!=0x50433632)throw new Error("Pose atlas version");
            var n:int=data.readUnsignedShort();
            for(var i:int=0;i<n;i++){
                var type:String=data.readUTF(),id:String=data.readUTF();
                var length:int=data.readUnsignedShort(),span:uint=data.readUnsignedInt(),base:uint=data.position;
                var end:uint=base+span;
                if(end>data.length||end<base+8)throw new Error("Pose atlas length");
                var bytes:uint=data.readUnsignedInt(),maps:uint=data.position;
                var nodes:int=data.readUnsignedShort();
                var form:PoseBook=new PoseBook();
                form.id=id;form.base=base;form.maps=maps;
                for(var j:int=0;j<nodes;j++){
                    var kind:String=data.readUTF();
                    var runs:int=data.readUnsignedShort();
                    form.types.push(kind);
                    if(j){
                        var link:String=kind+"/"+runs;
                        form.links[link]=form.links[link]===undefined?j:-1;
                    }
                    form.frames.push(runs);form.start.push(data.position);
                    data.position+=runs*4;
                }
                if(form.frames[0]!=length||data.position>maps+bytes)throw new Error("Pose map dimensions");
                data.position=maps+bytes;
                form.amount=data.readUnsignedShort();form.table=data.position;
                if(form.table+16*form.amount>end)throw new Error("Pose directory length");
                var key:String=type+"/"+length;
                if(!forms[key])forms[key]=[];
                forms[key].push(form);
                data.position=end;
            }
            if(data.position!=data.length)throw new Error("Pose atlas tail");
        }
        public function begin():void{
            restore();epoch++;
            matched=missed=detached=relocated=0;
            var remaining:int=queue.length;
            while(size>LIMIT&&remaining-->0){
                var key:uint=uint(queue.shift());
                var old:InkFrame=cache[key];
                if(old.epoch+1>=epoch){
                    queue.push(key);continue;
                }
                size-=old.art.width*old.art.height;
                old.art.dispose();delete cache[key];
            }
        }
        public function get showing():Boolean{return count>0}
        public function knows(mc:MovieClip,id:String):Boolean{
            if(!mc)return false;
            if(bound[mc])return true;
            var options:Array=forms[getQualifiedClassName(mc)+"/"+mc.totalFrames];
            if(!options)return false;
            // The player's persistent ID can be unchanged on transformation.
            // Resolve a shared class only through an unambiguous real owner.
            if(options.length==1)bound[mc]=options[0];
            else for each(var option:PoseBook in options)if(option.id==id)bound[mc]=option;
            return bound[mc]!=null;
        }
        public function hasLayers(mc:MovieClip):Boolean{
            var f:PoseBook=bound[mc];
            if(!f||mc.currentFrame<1||mc.currentFrame>f.frames[0])return false;
            data.position=f.start[0]+(mc.currentFrame-1)*4;
            return data.readUnsignedInt()!=0;
        }
        // Do all lookups before committing. Adding a child would otherwise
        // shift the indices of the next leaf and desynchronise layered art.
        public function gather(mc:MovieClip,phase:int,node:int=0,branch:DisplayObjectContainer=null):int{
            var f:PoseBook=bound[mc];
            motion=0;available=0;
            if(!f||mc.totalFrames!=f.frames[0])return -1;
            var first:int=count;
            walk(f,node,branch||mc,phase,0);
            return count-first;
        }
        // Some clones are pulled out of the parent and become independent
        // FighterAttackers. Only follow unique tracks of this exact owner.
        public function cloneNode(main:MovieClip,sub:MovieClip):int{
            var f:PoseBook=bound[main];
            if(!f||!sub)return -1;
            var kind:String=getQualifiedClassName(sub);
            if(kind=="flash.display::MovieClip"&&(f.id!="naruto_ver1"||sub.name!="wj"))return -1;
            var node:int=int(f.links[kind+"/"+sub.totalFrames]);
            return node>0?node:-1;
        }
        private function childFits(p:DisplayObjectContainer,f:PoseBook,node:int,x:Number,y:Number):Boolean{
            if(!p||p.name=="bdmn"||p.name=="AImain"||p.name.indexOf("atm")!=-1)return false;
            var clip:MovieClip=p as MovieClip;
            return (clip?clip.totalFrames:1)==f.frames[node]&&getQualifiedClassName(p)==f.types[node]&&
                Math.abs(p.x-x)<.16&&Math.abs(p.y-y)<.16;
        }
        private function childAt(p:DisplayObjectContainer,first:DisplayObject,f:PoseBook,node:int,x:Number,y:Number):DisplayObjectContainer{
            var s:DisplayObjectContainer=first as DisplayObjectContainer;
            if(childFits(s,f,node,x,y))return s;
            var found:DisplayObjectContainer;
            for(var j:int=0;j<p.numChildren;j++){
                s=p.getChildAt(j) as DisplayObjectContainer;
                if(!childFits(s,f,node,x,y))continue;
                if(found)return null;
                found=s;
            }
            if(found)relocated++;
            return found;
        }
        private function fits(s:Shape,w:int,h:int,x:Number,y:Number):Boolean{
            if(!s)return false;
            var m:Matrix=s.transform.matrix,r:Rectangle=s.getBounds(s);
            return m&&Math.round(r.width)==w&&Math.round(r.height)==h&&
                Math.abs(m.tx+m.a*r.x+m.c*r.y-x)<=.16&&
                Math.abs(m.ty+m.b*r.x+m.d*r.y-y)<=.16;
        }
        private function leafAt(p:DisplayObjectContainer,first:DisplayObject,w:int,h:int,x:Number,y:Number):Shape{
            if(fits(first as Shape,w,h,x,y))return first as Shape;
            var found:Shape;
            for(var j:int=0;j<p.numChildren;j++){
                var s:Shape=p.getChildAt(j) as Shape;
                if(!fits(s,w,h,x,y))continue;
                if(found)return null;
                found=s;
            }
            if(found)relocated++;
            return found;
        }
        private function walk(f:PoseBook,node:int,p:DisplayObjectContainer,phase:int,depth:int):void{
            var sub:MovieClip=p as MovieClip;
            var current:int=sub?sub.currentFrame:1;
            if(depth>7||node>=f.frames.length||f.frames[node]!=(sub?sub.totalFrames:1)){
                missed++;return;
            }
            motion=uint((motion*65599+node*2659+current)>>>0);
            data.position=f.start[node]+(current-1)*4;
            var offset:uint=data.readUnsignedInt();
            if(!offset)return;
            data.position=f.maps+offset;
            var len:int=data.readUnsignedByte();
            for(var i:int=0;i<len;i++){
                var at:int=data.readUnsignedByte(),a:int=data.readUnsignedShort();
                var obj:DisplayObject=at<p.numChildren?p.getChildAt(at):null;
                var resume:uint;
                if(a&32768){
                    var child:DisplayObjectContainer=childAt(p,obj,f,a&32767,data.readShort()/8,data.readShort()/8);
                    if(!child){detached++;continue}
                    if(!child.visible||child.alpha<=0)continue;
                    resume=data.position;
                    walk(f,a&32767,child,phase,depth+1);
                    data.position=resume;
                    continue;
                }
                var b:int=data.readUnsignedShort(),w:int=data.readUnsignedShort(),h:int=data.readUnsignedShort();
                var x:Number=data.readShort()/8,y:Number=data.readShort()/8;
                var s:Shape=leafAt(p,obj,w,h,x,y);
                if(!s){missed++;continue}
                if(!s.visible||s.alpha<=0||s.mask)continue;
                var m:Matrix=s.transform.matrix,r:Rectangle=s.getBounds(s);
                matched++;
                if(a!=b)available++;
                var code:int=phase?b:a;
                if(code==0||phase<0)continue;
                var duplicate:Boolean=false;
                for(var k:int=0;k<count;k++)if(slots[k].uses(s)){duplicate=true;break}
                if(duplicate){missed++;continue}
                resume=data.position;
                var cel:InkFrame=getCel(f,code);
                data.position=resume;
                if(count==slots.length)slots.push(new PaintLeaf());
                slots[count++].prepare(s,cel,r,m);
            }
        }
        private function getCel(f:PoseBook,n:int):InkFrame{
            if(n>f.amount)throw new Error("Unknown drawing");
            var key:uint=f.table+16*(n-1);
            var value:InkFrame=cache[key];
            if(!value){
                data.position=key;
                value=new InkFrame();
                value.x=data.readShort();value.y=data.readShort();
                var w:int=data.readUnsignedShort(),h:int=data.readUnsignedShort();
                var address:uint=data.readUnsignedInt(),bytes:uint=data.readUnsignedInt();
                data.position=f.base+address;
                scratch.length=0;
                data.readBytes(scratch,0,bytes);
                scratch.uncompress();scratch.position=0;
                if(scratch.length!=4*w*h)throw new Error("Drawing dimensions");
                value.art=new BitmapData(w,h,true,0);
                value.art.setPixels(value.art.rect,scratch);
                cache[key]=value;queue.push(key);
                size+=w*h;
            }
            value.epoch=epoch;
            return value;
        }
        public function commit():void{
            for(var i:int=0;i<count;i++)slots[i].show();
        }
        public function restore():void{
            while(count>0)slots[--count].undo();
        }
        public function dispose():void{
            restore();
            for each(var old:InkFrame in cache)old.art.dispose();
            cache=new Dictionary();queue=[];forms={};bound=new Dictionary(true);
            scratch.clear();data.clear();
        }
    }
}
import flash.display.*;
import flash.geom.*;
internal final class PoseBook {
    public var id:String;
    public var base:uint,maps:uint,table:uint,amount:int;
    public var frames:Vector.<int>=new Vector.<int>();
    public var start:Vector.<uint>=new Vector.<uint>();
    public var types:Vector.<String>=new Vector.<String>();
    public var links:Object={};
}
internal final class InkFrame {
    public var x:int,y:int,art:BitmapData,epoch:uint;
}
internal final class PaintLeaf {
    private var picture:Bitmap=new Bitmap(null,PixelSnapping.NEVER,false);
    private var stock:Shape;
    private var applied:Boolean;
    public function uses(s:Shape):Boolean{return stock===s}
    public function prepare(s:Shape,cel:InkFrame,b:Rectangle,m:Matrix):void{
        stock=s;
        var x:Number=cel.x+b.x,y:Number=cel.y+b.y;
        m.tx+=m.a*x+m.c*y;
        m.ty+=m.b*x+m.d*y;
        picture.bitmapData=cel.art;picture.smoothing=false;
        picture.transform.matrix=m;
        picture.transform.colorTransform=s.transform.colorTransform;
        picture.blendMode=s.blendMode;
        picture.filters=s.filters;
    }
    public function show():void{
        if(!stock||!stock.parent||!stock.visible)return;
        var owner:DisplayObjectContainer=stock.parent;
        owner.addChildAt(picture,owner.getChildIndex(stock)+1);
        applied=true;
        stock.visible=false;
    }
    public function undo():void{
        if(applied&&stock)stock.visible=true;
        applied=false;stock=null;
        if(picture.parent)picture.parent.removeChild(picture);
        picture.bitmapData=null;
    }
}
